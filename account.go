package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
)

// The service is a single-user process. Serialize registration, refresh,
// logout, and inference. Never put a credential in this UI model cache.
var planGate sync.Mutex
var requestVaultKey = keyFromParent
var modelBase, modelProfile string
var visibleModels = map[string]bool{}

func clearCatalog() {
	modelBase, modelProfile = "", ""
	visibleModels = map[string]bool{}
}

func (h *Hub) account(ctx context.Context, q Request) (any, error) {
	if !planGate.TryLock() {
		return nil, errors.New("账号操作或分析尚未结束，请等待完成或先停止任务")
	}
	defer planGate.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	base := filepath.Dir(h.dir)
	vault := &vaultUse{base: base, request: requestVaultKey}
	defer vault.close()
	ctx = context.WithValue(ctx, operationKey{}, vault)
	switch q.Action {
	case "account-login", "account-status":
		clearCatalog()
		var view Map
		var err error
		if q.Action == "account-login" {
			view, err = siwcLogin(ctx, base, q.Profile)
		} else {
			view, err = siwcStatus(ctx, base)
		}
		if err != nil {
			return nil, err
		}
		if !q.WithModels {
			return view, nil
		}
		// One deliberate "connect" operation can include checking the catalog.
		// Never follow this request with another account-status call on error.
		profile, _ := view["active"].(string)
		accounts, _ := view["accounts"].([]Map)
		for _, a := range accounts {
			if profile == "" || a["id"] != profile || a["authorized"] != true {
				continue
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			catalog, err := loadCatalog(ctx, base, profile)
			if err != nil {
				// The login itself may already have succeeded. A sanitized
				// catalog error must not be interpreted as an OAuth failure.
				var issue *planIssue
				if errors.As(err, &issue) {
					view["modelProblem"] = issue.message
				} else {
					view["modelProblem"] = userError(err)
				}
				return view, nil
			}
			view["models"] = catalog["models"]
			break
		}
		return view, nil
	case "account-logout":
		clearCatalog()
		return siwcLogout(ctx, base, q.Profile)
	case "plan-read", "plan-models":
		if q.Profile == "" {
			return nil, errors.New("请先选择账号，并授权使用 ChatGPT 套餐")
		}
	default:
		return nil, errors.New("不支持的账号操作")
	}
	if q.Action == "plan-read" {
		// This declaration is required on each individual request. It is never
		// persisted as a setting and never substitutes for local session checks.
		if !q.Confirmed {
			return nil, errors.New("本次尚未确认发送材料，请核对所选论文、账号和模型")
		}
		if strings.TrimSpace(q.Prompt) == "" || len(q.Prompt) > 2<<20 {
			return nil, errors.New("阅读材料为空或超过 2 MiB，请缩小阅读范围")
		}
		if base != modelBase || q.Profile != modelProfile || !visibleModels[q.Model] {
			return nil, errors.New("请先在账号设置里刷新并选择当前账号可用的模型")
		}
	}
	clearCatalog()
	access, e := siwcAccess(ctx, base, q.Profile, false)
	if e != nil {
		return nil, e
	}
	result, err := catalogForAccess(ctx, base, q.Profile, access)
	if err != nil {
		return nil, err
	}
	if q.Action == "plan-models" {
		return result, nil
	}
	if !visibleModels[q.Model] {
		clearCatalog()
		return nil, errors.New("模型列表已变化，本次未发送论文。请刷新账号并重新选择模型")
	}
	// Never automatically resubmit material, even on HTTP 401. On error the
	// account picker must be refreshed before the next confirmed submission.
	answer, err := planRead(ctx, access, q.Model, q.Prompt, q.Images)
	if err != nil {
		clearCatalog()
		return nil, err
	}
	return Map{"text": answer}, nil
}

func loadCatalog(ctx context.Context, base, profile string) (Map, error) {
	access, err := siwcAccess(ctx, base, profile, false)
	if err != nil {
		return nil, err
	}
	return catalogForAccess(ctx, base, profile, access)
}
func catalogForAccess(ctx context.Context, base, profile, access string) (Map, error) {
	// Verify visibility against the current access token again before any
	// content leaves this computer. The catalog request contains no paper.
	result, err := planModels(ctx, access)
	if err != nil {
		return nil, err
	}
	models, _ := result["models"].([]Map)
	for _, m := range models {
		if id, ok := m["id"].(string); ok && id != "" {
			visibleModels[id] = true
		}
	}
	if len(visibleModels) == 0 {
		return nil, errors.New("此账号没有可用模型，请检查账号与工作区权限")
	}
	modelBase, modelProfile = base, profile
	return result, nil
}
