package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func testReadingMap() Analysis {
	a := Analysis{Title: "Test", Summary: "要点", Tags: []string{"采样"}}
	for _, id := range analysisIDs {
		a.Branches = append(a.Branches, Branch{ID: id, Label: "关键词", Items: []Item{
			{Title: "定理", Body: "先平方\n$$x=\\frac{1}{2}$$", Source: "§1", Page: 1, Basis: "推导"},
		}})
	}
	return a
}

func TestReadingManual(t *testing.T) {
	a := testReadingMap()
	a.Branches[1], a.Branches[0] = a.Branches[0], a.Branches[1]
	b, _ := json.Marshal(a)
	got, err := parseAnalysis("\ufeff\x60\x60\x60json\r\n" + string(b) + "\r\n\x60\x60\x60\n")
	if err != nil {
		t.Fatal(err)
	}
	if got.Branches[0].ID != "origin" || got.Branches[3].Items[0].Body != a.Branches[3].Items[0].Body || got.ShortTitle != "Test" || got.Links == nil {
		t.Error("bad order, escaped math, or defaults")
	}
	for _, input := range []string{"", "null", "{}", "[]", string(b) + string(b), string(b) + "说明", string(b[:len(b)-1]), strings.Replace(string(b), "proof", "related", 1), strings.Replace(string(b), "推导", "猜猜看", 1), strings.Replace(string(b), "\\\\frac", "\\frac", 1)} {
		if _, err := parseAnalysis(input); err == nil {
			t.Errorf("invalid map accepted: %.40s", input)
		}
	}
}
