package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

type Analysis struct {
	Title      string   `json:"title"`
	Authors    string   `json:"authors"`
	Year       string   `json:"year"`
	ShortTitle string   `json:"shortTitle"`
	Summary    string   `json:"summary"`
	Tags       []string `json:"tags"`
	Branches   []Branch `json:"branches"`
	Links      []Link   `json:"links"`
}

type Branch struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Items []Item `json:"items"`
}

type Item struct {
	Quote       string `json:"quote,omitempty"`
	Step        string `json:"step,omitempty"`
	Assumption  string `json:"assumption,omitempty"`
	Reason      string `json:"reason,omitempty"`
	Uncertainty string `json:"uncertainty,omitempty"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	Source      string `json:"source"`
	Page        int    `json:"page"`
	Basis       string `json:"basis"`
}

type Link struct {
	Quote  string `json:"quote,omitempty"`
	Page   int    `json:"page,omitempty"`
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
}

var analysisIDs = []string{"origin", "idea", "method", "proof", "result", "future", "related"}
var analysisBases = []string{"原文", "推导", "推测", "待核对"}

// Accept one complete object, optionally fenced, and restore canonical branch order.
func parseAnalysis(raw string) (Analysis, error) {
	var a Analysis
	raw = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "\ufeff"))
	if len(raw) > 4<<20 || !utf8.ValidString(raw) {
		return Analysis{}, errors.New("请使用 4 MiB 以内的 UTF-8 导图 JSON")
	}
	const fence = "\x60\x60\x60"
	if strings.HasPrefix(raw, fence) && strings.HasSuffix(raw, fence) && len(raw) >= 6 {
		head, rest, ok := strings.Cut(raw[:len(raw)-3], "\n")
		if ok && (strings.EqualFold(strings.TrimSpace(head), fence+"json") || strings.TrimSpace(head) == fence) {
			raw = strings.TrimSpace(rest)
		}
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		var se *json.SyntaxError
		var te *json.UnmarshalTypeError
		if errors.As(err, &se) {
			return Analysis{}, fmt.Errorf("导图 JSON 格式有误（字节位置 %d），请确认内容完整且公式中的反斜线已转义", se.Offset)
		}
		if errors.As(err, &te) && te.Field != "" {
			return Analysis{}, fmt.Errorf("导图字段 %s 的类型有误，请按模板检查字符串、数组和页码", te.Field)
		}
		return Analysis{}, errors.New("请输入符合精读模板的完整 JSON 对象，不含其他字段或说明")
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		return Analysis{}, errors.New("导图 JSON 末尾还有其他内容，请只粘贴一个完整对象")
	}
	a.Title = strings.TrimSpace(a.Title)
	a.Authors = strings.TrimSpace(a.Authors)
	a.Year = strings.TrimSpace(a.Year)
	a.ShortTitle = strings.TrimSpace(a.ShortTitle)
	a.Summary = strings.TrimSpace(a.Summary)
	if a.Title == "" || a.Summary == "" {
		return Analysis{}, errors.New("导图缺少论文标题 title 或摘要 summary")
	}
	if a.ShortTitle == "" {
		a.ShortTitle = a.Title
	}
	if a.Tags == nil {
		a.Tags = []string{}
	}
	if a.Links == nil {
		a.Links = []Link{}
	}
	if len(a.Branches) != len(analysisIDs) {
		return Analysis{}, errors.New("导图需包含七个分支，请检查 JSON 是否完整")
	}
	// Restore canonical branch order when a pasted object has reordered them.
	index := make(map[string]Branch)
	for _, b := range a.Branches {
		index[strings.TrimSpace(b.ID)] = b
	}
	for i, id := range analysisIDs {
		b, ok := index[id]
		if !ok {
			return Analysis{}, fmt.Errorf("导图缺少分支 %s，请核对分支 id 是否重复或拼错", id)
		}
		b.ID = id
		b.Label = strings.TrimSpace(b.Label)
		if b.Label == "" || len(b.Items) == 0 {
			return Analysis{}, fmt.Errorf("分支 %s 需要 label 和至少一个条目", id)
		}
		for j := range b.Items {
			item := &b.Items[j]
			item.Title = strings.TrimSpace(item.Title)
			item.Quote = strings.TrimSpace(item.Quote)
			if utf8.RuneCountInString(item.Quote) > 600 {
				return Analysis{}, fmt.Errorf("分支 %s 第 %d 项的引文超过 600 字，请选短句", id, j+1)
			}

			item.Body = strings.TrimSpace(item.Body)
			item.Source = strings.TrimSpace(item.Source)
			item.Basis = strings.TrimSpace(item.Basis)
			if item.Title == "" || item.Body == "" {
				return Analysis{}, fmt.Errorf("分支 %s 第 %d 项缺少标题或正文", id, j+1)
			}
			if strings.ContainsAny(item.Body, "\b\f\x00") {
				return Analysis{}, fmt.Errorf("分支 %s 第 %d 项含控制字符，请检查 JSON 中的公式反斜线是否已写两次", id, j+1)
			}
			valid := false
			for _, v := range analysisBases {
				if item.Basis == v {
					valid = true
					break
				}
			}
			if !valid {
				return Analysis{}, fmt.Errorf("分支 %s 第 %d 项的 basis 须为原文、推导、推测或待核对", id, j+1)
			}
		}
		a.Branches[i] = b
	}
	for i := range a.Links {
		link := &a.Links[i]
		link.ID = strings.TrimSpace(link.ID)
		link.Quote = strings.TrimSpace(link.Quote)
		if utf8.RuneCountInString(link.Quote) > 600 {
			return Analysis{}, errors.New("论文关系引文超过 600 字")
		}
		link.Kind = strings.TrimSpace(link.Kind)
		link.Reason = strings.TrimSpace(link.Reason)
		if link.ID == "" || link.Kind == "" || link.Reason == "" {
			return Analysis{}, fmt.Errorf("第 %d 条论文关系缺少 id、kind 或 reason。无库内关联请用空数组", i+1)
		}
	}
	return a, nil
}

// Computed from this library only. Never accept a model-supplied verification flag.
func linkHits(p Paper) map[string]bool {
	found := map[string]bool{}
	cache := map[int]string{}
	for _, l := range p.Data.Links {
		if l.Page < 1 || l.Page > len(p.Pages) {
			continue
		}
		quote := strings.Join(strings.Fields(l.Quote), "")
		if utf8.RuneCountInString(quote) < 8 {
			continue
		}
		if _, ok := cache[l.Page]; !ok {
			cache[l.Page] = strings.Join(strings.Fields(p.Pages[l.Page-1]), "")
		}
		if strings.Contains(cache[l.Page], quote) {
			found[l.ID] = true
		}
	}
	return found
}
