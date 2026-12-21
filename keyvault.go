package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
)

const vaultVersion = "AKASHA-VAULT-1\n"
const vaultFile = "plan.vault"

var replies = make(chan string, 1)
var keyGate sync.Mutex
var gateFailed bool
var pipeStopped = make(chan struct{})
var errKey = errors.New("钥匙串访问未完成，已停止本次操作。可继续本地阅读，不会自动重试")
var errKeyCanceled = errors.New("已取消钥匙串访问。可继续本地阅读，不会自动重试")
var errKeyDenied = errors.New("钥匙串未获授权或验证失败。可继续本地阅读，不会自动重试")
var errKeyLocked = errors.New("系统当前不允许钥匙串交互。可继续本地阅读，不会自动重试")
var errKeyMissing = errors.New("找不到原钥匙串项目。已保留加密记录，未创建替代密钥。可继续本地阅读")
var errKeyTimeout = errors.New("等待钥匙串回应超时，本次运行已暂停账号操作。可继续本地阅读，下次启动也不会自动重试")
var errVault = errors.New("无法验证本机授权文件，请确认当前用户、钥匙串和数据目录")

func init() {
	if runtime.GOOS == "darwin" {
		siwcReadFile = readVaultContext
		siwcSaveFile = writeVaultContext
	}
}

// Parent process owns the two anonymous pipes. No key is put into environment
// variables, arguments, JS, backups or logs. EOF initiates service shutdown.
func vaultPipe(stop context.CancelFunc) {
	defer stop()
	defer close(pipeStopped)
	s := bufio.NewScanner(os.Stdin)
	s.Buffer(make([]byte, 256), 1024)
	for s.Scan() {
		select {
		case replies <- s.Text():
		default:
		}
	}
}

func keyFromParent(create bool) ([]byte, error) {
	if len(os.Args) < 2 || os.Args[1] != "--native" {
		return nil, errors.New("请通过虚空终端 Mac 应用使用账号功能")
	}
	keyGate.Lock()
	defer keyGate.Unlock()
	if gateFailed {
		return nil, errKeyTimeout
	}
	select {
	case <-replies:
	default:
	}
	request := "AKASHA-KEY-READ"
	if create {
		request = "AKASHA-KEY-CREATE"
	}
	if _, e := fmt.Fprintln(os.Stdout, request); e != nil {
		return nil, errKey
	}
	select {
	case line := <-replies:
		return parseVaultReply(line)
	case <-pipeStopped:
		return nil, errKey
	case <-time.After(90 * time.Second):
		gateFailed = true
		return nil, errKeyTimeout
	}
}

func parseVaultReply(line string) ([]byte, error) {
	switch line {
	case "CANCELLED":
		return nil, errKeyCanceled
	case "DENIED":
		return nil, errKeyDenied
	case "LOCKED":
		return nil, errKeyLocked
	case "MISSING":
		return nil, errKeyMissing
	}
	if len(line) != 48 || line[:4] != "KEY " {
		return nil, errKey
	}
	key, err := base64.StdEncoding.Strict().DecodeString(line[4:])
	if err != nil || len(key) != 32 {
		clear(key)
		return nil, errKey
	}
	return key, nil
}

// One user action, one parent lookup at most. Login and rotating refresh may
// require several authenticated reads and writes. Memoize errors too. This
// object is used synchronously under planGate, never shared between actions.
// The context binds the key to this request, never to a process-wide cache.
type operationKey struct{}
type vaultUse struct {
	base    string
	request func(bool) ([]byte, error)
	tried   bool
	value   []byte
	err     error
}

func (v *vaultUse) close() {
	clear(v.value)
	v.value = nil
	v.err = errKey
	v.tried = true
}
func operationSecret(ctx context.Context, base string, create bool) ([]byte, error) {
	v, _ := ctx.Value(operationKey{}).(*vaultUse)
	if v == nil || v.base != base {
		return nil, errKey
	}
	if !v.tried {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		v.tried = true
		v.value, v.err = v.request(create)
	}
	return v.value, v.err
}
func vaultCipher(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errKey
	}
	b, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCM(b)
}
func sealRecord(key, raw []byte) ([]byte, error) {
	a, e := vaultCipher(key)
	if e != nil {
		return nil, e
	}
	n := make([]byte, a.NonceSize())
	if _, e = rand.Read(n); e != nil {
		return nil, e
	}
	return a.Seal(append([]byte(vaultVersion), n...), n, raw, []byte(vaultVersion)), nil
}
func unsealRecord(key, buf []byte) ([]byte, error) {
	a, e := vaultCipher(key)
	if e != nil {
		return nil, e
	}
	k := len(vaultVersion) + a.NonceSize()
	if len(buf) < k+a.Overhead() || !bytes.HasPrefix(buf, []byte(vaultVersion)) {
		return nil, errVault
	}
	plain, e := a.Open(nil, buf[len(vaultVersion):k], buf[k:], []byte(vaultVersion))
	if e != nil {
		return nil, errVault
	}
	return plain, nil
}

// Only a private local directory and regular, single-link credential file
// owned by this user are accepted. Reject links before contacting Keychain.
func vaultOwner(st os.FileInfo) bool {
	sys, ok := st.Sys().(*syscall.Stat_t)
	return ok && sys.Uid == uint32(os.Getuid()) && (st.IsDir() || sys.Nlink == 1)
}
func vaultDirectory(base string) bool {
	st, e := os.Lstat(base)
	return e == nil && st.IsDir() && vaultOwner(st) && st.Mode().Perm()&0022 == 0
}
func privateVault(st os.FileInfo) bool {
	return st.Mode().IsRegular() && st.Mode().Perm() == 0600 && vaultOwner(st) && st.Size() <= 16<<20
}

func readVaultContext(ctx context.Context, base string) ([]byte, error) {
	if !vaultDirectory(base) {
		return nil, errVault
	}
	path := filepath.Join(base, vaultFile)
	st, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return nil, os.ErrNotExist
	}
	if e != nil || !privateVault(st) {
		return nil, errVault
	}
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, errVault
	}
	defer f.Close()
	actual, e := f.Stat()
	if e != nil || !privateVault(actual) || !os.SameFile(st, actual) {
		return nil, errVault
	}
	b, e := io.ReadAll(io.LimitReader(f, 16<<20))
	if e != nil {
		return nil, errVault
	}
	key, e := operationSecret(ctx, base, false)
	if e != nil {
		return nil, e
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	return unsealRecord(key, b)
}
func writeVaultContext(ctx context.Context, base string, raw []byte) error {
	if !vaultDirectory(base) {
		return errVault
	}
	path := filepath.Join(base, vaultFile)
	st, e := os.Lstat(path)
	fresh := os.IsNotExist(e)
	if !fresh && (e != nil || !privateVault(st)) {
		return errVault
	}
	key, e := operationSecret(ctx, base, fresh)
	if e != nil {
		return e
	}
	// Never initialize the host record after a cancelled first connection.
	// An already rotated refresh token must still be made durable.
	if fresh && ctx.Err() != nil {
		return ctx.Err()
	}
	b, e := sealRecord(key, raw)
	if e != nil {
		return e
	}
	tmp, e := os.CreateTemp(base, ".vault-*")
	if e != nil {
		return errVault
	}
	defer os.Remove(tmp.Name())
	if _, e = tmp.Write(b); e == nil {
		e = tmp.Sync()
	}
	if closeErr := tmp.Close(); e == nil {
		e = closeErr
	}
	if e != nil || os.Rename(tmp.Name(), path) != nil {
		return errors.New("无法保存加密授权记录，请检查本机磁盘空间和权限")
	}
	return nil
}
