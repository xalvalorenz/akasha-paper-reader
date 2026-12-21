package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

const configVersion = 3

type Map = map[string]any
type Settings struct {
	Engine  string `json:"engine"`
	Version int    `json:"version"`
	Focus   string `json:"focus"`
	Model   string `json:"model"`
	Relate  bool   `json:"relate"`
	Auto    bool   `json:"auto"`
	Last    string `json:"last"`
}
type Exchange struct {
	Q string `json:"q"`
	A string `json:"a"`
}
type Paper struct {
	Math        []Formula                `json:"math,omitempty"`
	MathVersion int                      `json:"mathVersion,omitempty"`
	MathClipped bool                     `json:"mathClipped,omitempty"`
	Corrections map[string]RefCorrection `json:"corrections,omitempty"`
	LocalTitle  string                   `json:"localTitle,omitempty"`
	Visuals     []int                    `json:"visuals,omitempty"`
	ID          string                   `json:"id"`
	Name        string                   `json:"name"`
	Added       int64                    `json:"added"`
	Mode        string                   `json:"mode"`
	Pages       []string                 `json:"pages"`
	Star        bool                     `json:"star"`
	Note        string                   `json:"note"`
	Chat        []Exchange               `json:"chat"`
	Data        Analysis                 `json:"data"`
	Revision    int                      `json:"revision"`
}
type Hub struct {
	refs        map[string]ReferenceSet
	corrections map[string]map[string]RefCorrection
	resolved    map[string][]ReferenceMatch
	sync.Mutex
	dir      string
	cfg      Settings
	records  map[string]Map
	warnings []string
	shutdown context.CancelFunc
}
type Request struct {
	WithModels                                                           bool      `json:"withModels,omitempty"`
	Math                                                                 []Formula `json:"math,omitempty"`
	MathVersion                                                          int
	MathClipped                                                          bool
	MathIndex                                                            int
	MathChanges                                                          []MathChange
	RefKey                                                               string
	Correction                                                           RefCorrection
	Peek                                                                 bool  `json:"peek"`
	Confirmed                                                            bool  `json:"confirmed"`
	Visuals                                                              []int `json:"visuals,omitempty"`
	Profile, Model, Prompt, Mode                                         string
	Images                                                               [][]byte
	ID, Action, Name, Title, Authors, Note, Question, Raw, Focus, Engine string
	Relate, Auto, Star                                                   bool
	Pages                                                                []string
	File                                                                 []byte
	Revision                                                             int
}

var paperID = regexp.MustCompile(`^(barron|tensor|[a-f0-9]{32})$`)

// Only files directly managed by the library can become API responses or
// backup entries. A link in the Papers directory must not expose its target.
func openRegular(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, errors.New("文件类型无效，请核对论文库目录")
	}
	return f, nil
}
func readRegular(path string) ([]byte, error) {
	f, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}
func writeSafe(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".write-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func (h *Hub) path(id, ext string) string { return filepath.Join(h.dir, id+ext) }
func (h *Hub) saveConfig(cfg Settings) error {
	b, _ := json.Marshal(cfg)
	if err := writeSafe(h.path("preferences", ".json"), b); err != nil {
		return err
	}
	h.cfg = cfg
	return nil
}
func (h *Hub) index(p Paper) {
	h.indexReferences(p)
	a := p.Data
	if a.Tags == nil {
		a.Tags = []string{}
	}
	if a.Links == nil {
		a.Links = []Link{}
	}
	h.records[p.ID] = Map{"id": p.ID, "revision": p.Revision, "name": p.Name, "added": p.Added, "mode": p.Mode, "star": p.Star, "title": a.Title, "shortTitle": a.ShortTitle, "authors": a.Authors, "year": a.Year, "tags": a.Tags, "summary": a.Summary, "links": a.Links, "hits": linkHits(p), "count": len(p.Pages), "notes": len(p.Note) > 0 || len(p.Chat) > 0}
}
func (h *Hub) save(p Paper) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err = writeSafe(h.path(p.ID, ".json"), b); err != nil {
		return err
	}
	h.index(p)
	return nil
}
func (h *Hub) read(id string) (Paper, error) {
	if !paperID.MatchString(id) {
		return Paper{}, errors.New("无效的论文编号")
	}
	b, e := readRegular(h.path(id, ".json"))
	if e != nil {
		return Paper{}, errors.New("找不到这份论文，请重新打开论文库或检查本机存储")
	}
	var p Paper
	damaged := errors.New("论文记录损坏，请从备份恢复")
	if !utf8.Valid(b) || json.Unmarshal(b, &p) != nil || p.ID != id || len(p.Pages) < 1 || len(p.Data.Branches) != len(analysisIDs) {
		return Paper{}, damaged
	}
	for i, branch := range p.Data.Branches {
		if branch.ID != analysisIDs[i] || len(branch.Items) == 0 {
			return Paper{}, damaged
		}
	}
	enrichDemo(&p)
	return p, nil
}

func (h *Hub) seed() error {
	for i, id := range []string{"barron", "tensor"} {
		raw, err := assets.ReadFile("sample/" + id + ".json")
		if err != nil {
			return err
		}
		data, err := parseAnalysis(string(raw))
		if err != nil {
			return err
		}
		b, err := assets.ReadFile("sample/" + id + ".md")
		if err != nil {
			return err
		}
		p := Paper{ID: id, Mode: "sample", Name: id + ".md", Data: data, Pages: strings.Split(string(b), "\f"), Added: time.Now().UnixMilli() - int64(i)}
		if err = h.create(p, b); err != nil {
			return err
		}
	}
	return nil
}

func newHub(dir string) (*Hub, error) {
	h := &Hub{dir: dir, records: map[string]Map{}, warnings: []string{}}
	defaults := Settings{Engine: "manual", Version: configVersion, Focus: "数学论文。重点解释方法的来历、假设的用途、关键证明与常数对维数的依赖。有依据时讨论与张量神经网络、秩复杂度或 Barron 空间的联系。", Auto: false, Relate: false, Last: "barron"}
	h.cfg = defaults
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	fresh := true
	for _, f := range files {
		name := f.Name()
		id := strings.TrimSuffix(name, filepath.Ext(name))
		if !paperID.MatchString(id) {
			continue
		}
		fresh = false
		if name == id+".source" {
			if _, e := os.Lstat(h.path(id, ".json")); os.IsNotExist(e) {
				h.warnings = append(h.warnings, "发现独立原件 "+name+"。重新导入同一文件可重建本地摘录。")
			}
			continue
		}
		if name != id+".json" {
			continue
		}
		p, e := h.read(id)
		if e != nil {
			h.warnings = append(h.warnings, name+" 无法读取，已保留原文件。请从备份恢复。")
			continue
		}
		if st, e := os.Lstat(h.path(id, ".source")); e != nil || !st.Mode().IsRegular() {
			h.warnings = append(h.warnings, "《"+localClip(p.Data.Title, 50)+"》缺少原件副本。可重新导入相同原件，已有笔记仍保留。")
		}
		h.index(p)
	}
	path := h.path("preferences", ".json")
	b, e := readRegular(path)
	switch {
	case os.IsNotExist(e):
		if fresh {
			if err = h.seed(); err != nil {
				return nil, err
			}
		}
		if err = h.saveConfig(defaults); err != nil {
			return nil, err
		}
	case e != nil:
		return nil, e
	default:
		cfg := defaults
		cfg.Version = 0
		if json.Unmarshal(b, &cfg) != nil || strings.TrimSpace(string(b)) == "null" {
			// Preserve the original settings before restoring defaults. Papers stay untouched.
			dest := fmt.Sprintf("%s.invalid-%d", path, time.Now().UnixNano())
			if e = writeSafe(dest, b); e != nil {
				return nil, e
			}
			h.warnings = append(h.warnings, "旧设置无法解析，已保存副本 "+filepath.Base(dest)+" 并恢复默认设置。")
			cfg = defaults
			cfg.Version = 0
		}
		if cfg.Version > configVersion {
			return nil, errors.New("本机论文库来自更新版本，请升级应用后重试")
		}
		migrate := cfg.Version < configVersion
		if cfg.Engine != "local" && cfg.Engine != "manual" && cfg.Engine != "plan" {
			cfg.Engine = "manual"
			migrate = true
		}
		if cfg.Version < configVersion {
			cfg.Model = ""
		}
		cfg.Version = configVersion
		if migrate {
			if err = h.saveConfig(cfg); err != nil {
				return nil, err
			}
		} else {
			h.cfg = cfg
		}
	}
	return h, nil
}
func (h *Hub) listing() Map {
	rows := make([]Map, 0, len(h.records))
	for _, r := range h.records {
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i]["added"] == rows[j]["added"] {
			return rows[i]["id"].(string) < rows[j]["id"].(string)
		}
		return rows[i]["added"].(int64) > rows[j]["added"].(int64)
	})
	return Map{"edges": h.referenceEdges(), "papers": rows, "config": h.cfg, "dir": h.dir, "warnings": h.warnings, "supportsPlan": true}
}

// Caller holds h.Lock or is constructing the library. Keep detached originals
// from interrupted imports and never replace an unreadable user record.
func (h *Hub) create(p Paper, data []byte) error {
	if _, e := os.Lstat(h.path(p.ID, ".json")); !os.IsNotExist(e) {
		return errors.New("已有同一论文的记录无法读取。为保护原笔记，未覆盖该文件，请检查备份。")
	}
	src := h.path(p.ID, ".source")
	old, e := readRegular(src)
	newSource := os.IsNotExist(e)
	if newSource {
		if err := writeSafe(src, data); err != nil {
			return err
		}
	} else if e != nil || !bytes.Equal(old, data) {
		return errors.New("论文库中的原件副本与本次文件不符，请先备份并检查本机存储")
	}
	if e = h.save(p); e != nil {
		if newSource {
			os.Remove(src)
		}
		return e
	}
	return nil
}
func (h *Hub) add(q Request) (Map, error) {
	if len(q.Pages) < 1 || len(q.Pages) > 500 || len(q.File) == 0 || len(q.File) > 32<<20 {
		return nil, errors.New("请选择不超过 32 MiB、500 页的非空文件")
	}
	switch strings.ToLower(filepath.Ext(q.Name)) {
	case ".pdf":
		if !bytes.Contains(q.File[:min(len(q.File), 1024)], []byte("%PDF-")) {
			return nil, errors.New("不是可识别的 PDF 文件，请检查原件")
		}
	case ".tex", ".txt", ".md":
		if !utf8.Valid(q.File) || len(bytes.TrimSpace(q.File)) == 0 {
			return nil, errors.New("请使用含有正文的 UTF-8 文本文件")
		}
	default:
		return nil, errors.New("仅支持 PDF、TeX、TXT、Markdown")
	}
	if q.Visuals != nil {
		if len(q.Visuals) != len(q.Pages) {
			return nil, errors.New("图文检测页数不符，请重新导入")
		}
		for _, v := range q.Visuals {
			if v < -1 || v > 3 {
				return nil, errors.New("页面检测数据无效")
			}
		}
	}
	size := 0
	for _, v := range q.Pages {
		size += len(v)
	}
	if size > 10<<20 {
		return nil, errors.New("正文超过 10 MiB，请按章拆分")
	}
	digest := sha256.Sum256(q.File)
	id := hex.EncodeToString(digest[:16])
	p := Paper{ID: id, Name: filepath.Base(q.Name), Added: time.Now().UnixMilli(), Mode: "local", Pages: q.Pages, Visuals: q.Visuals, Data: outline(q.Title, q.Authors, q.Pages)}
	if strings.EqualFold(filepath.Ext(p.Name), ".pdf") {
		if err := insertLayout(&p, q); err != nil {
			return nil, err
		}
		title := strings.TrimSuffix(p.Name, filepath.Ext(p.Name))
		if q.Title == "" || q.Title == title {
			if t := ReferenceIndex(p).Title; strings.TrimSpace(t) != "" && t != title {
				p.Data.Title = t
				p.Data.ShortTitle = localClip(t, 20)
			}
		}
	}
	p.LocalTitle = p.Data.Title
	h.Lock()
	defer h.Unlock()
	if h.records[id] != nil {
		if _, e := h.read(id); e != nil {
			return nil, e
		}
		src := h.path(id, ".source")
		prev, e := readRegular(src)
		repaired := os.IsNotExist(e)
		if repaired {
			if e = writeSafe(src, q.File); e != nil {
				return nil, e
			}
		} else if e != nil || !bytes.Equal(prev, q.File) {
			return nil, errors.New("已有记录的原件副本异常，未覆盖文件，请检查本机存储")
		}
		return Map{"id": id, "duplicate": true, "restored": repaired}, nil
	}
	if e := h.create(p, q.File); e != nil {
		return nil, e
	}
	h.resolved = ResolveReferences(h.refs)
	return Map{"id": id, "duplicate": false}, nil
}
func (h *Hub) run(ctx context.Context, q Request) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch q.Action {
	case "account-status", "account-login", "account-logout", "plan-models", "plan-read":
		return h.account(ctx, q)
	case "import":
		return h.add(q)
	}
	h.Lock()
	defer h.Unlock()
	switch q.Action {
	case "references":
		return h.referenceListing(q.ID), nil
	case "init":
		return h.listing(), nil
	case "settings":
		if q.Engine != "manual" && q.Engine != "local" && q.Engine != "plan" {
			return nil, errors.New("请选择有效的精读方式")
		}
		if len(q.Model) > 150 || strings.ContainsAny(q.Model, "\r\n\x00") {
			return nil, errors.New("请重新选择可用的模型")
		}
		if len(q.Focus) > 10000 {
			return nil, errors.New("研究要求过长，请缩短至 3000 字以内")
		}
		c := Settings{Engine: q.Engine, Version: configVersion, Focus: q.Focus, Model: q.Model, Auto: q.Auto, Relate: q.Relate, Last: h.cfg.Last}
		if err := h.saveConfig(c); err != nil {
			return nil, err
		}
		return h.listing(), nil
	case "quit":
		if h.shutdown != nil {
			go func() { time.Sleep(250 * time.Millisecond); h.shutdown() }()
		}
		return Map{}, nil
	case "load", "star", "rename", "note", "remove", "apply", "answer", "math-index", "math-edit", "math-propose", "ref-edit":
	default:
		return nil, errors.New("未知操作")
	}
	p, e := h.read(q.ID)
	if e != nil {
		return nil, e
	}
	if (q.Action == "apply" || q.Action == "answer") && p.Revision != q.Revision {
		return nil, errors.New("导图已有更新，请重新打开论文再导入")
	}
	switch q.Action {
	case "math-index", "math-edit", "math-propose", "ref-edit":
		if p.Revision != q.Revision {
			return nil, errors.New("本地版本已变化，请重新打开论文核对")
		}
		if err := h.modifyResearch(&p, q); err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if e = h.save(p); e != nil {
			return nil, e
		}
		return p, nil
	case "load":
		if !q.Peek && h.cfg.Last != p.ID {
			c := h.cfg
			c.Last = p.ID
			if e = h.saveConfig(c); e != nil {
				return nil, e
			}
		}
		return p, nil
	case "star":
		p.Star = q.Star
	case "note":
		p.Note = q.Note
	case "rename":
		if strings.TrimSpace(q.Title) == "" {
			return nil, errors.New("请输入题名")
		}
		p.Data.Title = strings.TrimSpace(q.Title)
		p.LocalTitle = p.Data.Title
		p.Data.Authors = q.Authors
		p.Data.ShortTitle = localClip(q.Title, 20)
		p.Revision++
	case "remove":
		meta := h.path(p.ID, ".json")
		if err := os.Remove(meta); err != nil {
			return nil, err
		}
		if err := os.Remove(h.path(p.ID, ".source")); err != nil && !os.IsNotExist(err) {
			if e = h.save(p); e != nil {
				return nil, errors.New("无法删除原件副本，记录恢复失败，请检查磁盘和备份")
			}
			return nil, errors.New("未能删除原件副本，已恢复论文记录，请检查文件权限")
		}
		delete(h.records, p.ID)
		delete(h.refs, p.ID)
		delete(h.corrections, p.ID)
		h.resolved = nil
		return h.listing(), nil
	case "apply":
		a, err := parseAnalysis(q.Raw)
		if err != nil {
			return nil, err
		}
		for i, branch := range a.Branches {
			for j, item := range branch.Items {
				if item.Page < 0 || item.Page > len(p.Pages) {
					a.Branches[i].Items[j].Page = 0
					a.Branches[i].Items[j].Basis = "待核对"
				}
			}
		}
		valid := []Link{}
		seen := map[string]bool{p.ID: true}
		for _, l := range a.Links {
			if h.records[l.ID] != nil && !seen[l.ID] {
				if l.Page < 0 || l.Page > len(p.Pages) {
					l.Page = 0
				}
				valid = append(valid, l)
				seen[l.ID] = true
			}
		}
		a.Links = valid
		p.Data = a
		if q.Mode != "edit" {
			p.Mode = "manual"
		}
		if q.Mode == "plan" {
			p.Mode = "plan"
		}
		p.Revision++
	case "answer":
		question, answer := strings.TrimSpace(q.Question), strings.TrimSpace(q.Raw)
		if question == "" || answer == "" {
			return nil, errors.New("请填写问题并粘贴完整回答")
		}
		if len(question) > 32000 || len(answer) > 4<<20 || strings.ContainsRune(answer, 0) {
			return nil, errors.New("请使用 4 MiB 以内的 UTF-8 文本回答，提问请控制在 32000 字节以内")
		}
		p.Chat = append(p.Chat, Exchange{Q: question, A: answer})
	}
	if e = h.save(p); e != nil {
		return nil, e
	}
	if q.Action == "apply" || q.Action == "answer" {
		return p, nil
	}
	return h.records[p.ID], nil
}

// Upgrade only the two unedited teaching fixtures when opening a 1.2 library.
// Compare the old fields and source bytes first. Do not write from a read.
func enrichDemo(p *Paper) {
	if p.Revision != 0 || p.Mode != "sample" || (p.ID != "barron" && p.ID != "tensor") || p.Data.Branches[0].Items[0].Quote != "" {
		return
	}
	original, err := assets.ReadFile("sample/" + p.ID + ".md")
	if err != nil || string(original) != strings.Join(p.Pages, "\f") {
		return
	}
	raw, err := assets.ReadFile("sample/" + p.ID + ".json")
	if err != nil {
		return
	}
	next, err := parseAnalysis(string(raw))
	if err != nil {
		return
	}
	prior, err := parseAnalysis(string(raw))
	if err != nil {
		return
	}
	for _, b := range prior.Branches {
		for j := range b.Items {
			x := &b.Items[j]
			x.Quote, x.Step, x.Assumption, x.Reason, x.Uncertainty = "", "", "", "", ""
		}
	}
	for j := range prior.Links {
		prior.Links[j].Page = 0
		prior.Links[j].Quote = ""
	}
	want, _ := json.Marshal(prior)
	have, _ := json.Marshal(p.Data)
	if bytes.Equal(want, have) {
		p.Data = next
	}
}
