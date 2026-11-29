package main

import "testing"

func mustResolver(t *testing.T, takes []Take) *Resolver {
	t.Helper()
	r, err := NewResolver(takes)
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}
	return r
}

func findRes(rep Report, refID string) Resolution {
	for _, res := range rep.Resolutions {
		if res.ReferenceID == refID {
			return res
		}
	}
	return Resolution{Status: "missing"}
}

func TestReplacedUniqueAudioMatch(t *testing.T) {
	takes := []Take{
		{ID: "t1", ShotID: "s1", Version: 1, VideoHash: "vh1", AudioFingerprint: "af1"},
		{ID: "t2", ShotID: "s1", Version: 2, VideoHash: "vh2", AudioFingerprint: "af1"},
	}
	refs := []Reference{{ID: "a1", Kind: RefAudio, TakeID: "t1"}}
	rep := mustResolver(t, takes).Resolve(refs)
	res := findRes(rep, "a1")
	if res.Status != StatusReplaced || res.NewTakeID != "t2" {
		t.Fatalf("期望替换为 t2，得到 %+v", res)
	}
	if rep.References[0].TakeID != "t2" {
		t.Fatalf("引用未更新: %+v", rep.References[0])
	}
}

func TestSubtitleMatchesVideoHash(t *testing.T) {
	takes := []Take{
		{ID: "t1", ShotID: "s1", Version: 1, VideoHash: "vh1", AudioFingerprint: "af1"},
		{ID: "t2", ShotID: "s1", Version: 2, VideoHash: "vh1", AudioFingerprint: "af9"},
	}
	refs := []Reference{{ID: "sub1", Kind: RefSubtitle, TakeID: "t1"}}
	rep := mustResolver(t, takes).Resolve(refs)
	if res := findRes(rep, "sub1"); res.Status != StatusReplaced || res.NewTakeID != "t2" {
		t.Fatalf("字幕应按画面哈希对应到 t2，得到 %+v", res)
	}
}

func TestKeptWhenLatest(t *testing.T) {
	takes := []Take{
		{ID: "t2", ShotID: "s1", Version: 2, VideoHash: "vh2", AudioFingerprint: "af2"},
	}
	refs := []Reference{{ID: "a1", Kind: RefAudio, TakeID: "t2"}}
	rep := mustResolver(t, takes).Resolve(refs)
	if res := findRes(rep, "a1"); res.Status != StatusKept {
		t.Fatalf("期望 kept，得到 %+v", res)
	}
}

func TestBrokenWhenTakeMissing(t *testing.T) {
	takes := []Take{
		{ID: "t1", ShotID: "s1", Version: 1, VideoHash: "vh1", AudioFingerprint: "af1"},
	}
	refs := []Reference{{ID: "a1", Kind: RefAudio, TakeID: "ghost"}}
	rep := mustResolver(t, takes).Resolve(refs)
	res := findRes(rep, "a1")
	if res.Status != StatusBroken {
		t.Fatalf("期望 broken，得到 %+v", res)
	}
	if len(rep.BrokenLinks) != 1 || rep.BrokenLinks[0].OldTakeID != "ghost" {
		t.Fatalf("断链记录缺失: %+v", rep.BrokenLinks)
	}
	if rep.References[0].TakeID != "ghost" {
		t.Fatalf("断链引用不应被改写: %+v", rep.References[0])
	}
}

func TestBrokenWhenNoFingerprintMatch(t *testing.T) {
	takes := []Take{
		{ID: "t1", ShotID: "s1", Version: 1, VideoHash: "vh1", AudioFingerprint: "af1"},
		{ID: "t2", ShotID: "s1", Version: 2, VideoHash: "vh2", AudioFingerprint: "af2"},
	}
	refs := []Reference{{ID: "a1", Kind: RefAudio, TakeID: "t1"}}
	rep := mustResolver(t, takes).Resolve(refs)
	if res := findRes(rep, "a1"); res.Status != StatusBroken {
		t.Fatalf("指纹不对应应断链，得到 %+v", res)
	}
}

func TestAmbiguousKeepsOriginal(t *testing.T) {
	takes := []Take{
		{ID: "t1", ShotID: "s1", Version: 1, VideoHash: "vh1", AudioFingerprint: "af1"},
		{ID: "t2", ShotID: "s1", Version: 2, VideoHash: "vh2", AudioFingerprint: "af1"},
		{ID: "t3", ShotID: "s1", Version: 3, VideoHash: "vh3", AudioFingerprint: "af1"},
	}
	refs := []Reference{{ID: "a1", Kind: RefAudio, TakeID: "t1"}}
	rep := mustResolver(t, takes).Resolve(refs)
	res := findRes(rep, "a1")
	if res.Status != StatusAmbiguous || len(res.Candidates) != 2 {
		t.Fatalf("期望 ambiguous 且 2 个候选，得到 %+v", res)
	}
	if rep.References[0].TakeID != "t1" {
		t.Fatalf("歧义时引用不应被改写: %+v", rep.References[0])
	}
}

func TestSupersedeChainDisambiguates(t *testing.T) {
	takes := []Take{
		{ID: "t1", ShotID: "s1", Version: 1, VideoHash: "vh1", AudioFingerprint: "af1", SupersededBy: "t3"},
		{ID: "t2", ShotID: "s1", Version: 2, VideoHash: "vh2", AudioFingerprint: "af1"},
		{ID: "t3", ShotID: "s1", Version: 3, VideoHash: "vh3", AudioFingerprint: "af1"},
	}
	refs := []Reference{{ID: "a1", Kind: RefAudio, TakeID: "t1"}}
	rep := mustResolver(t, takes).Resolve(refs)
	if res := findRes(rep, "a1"); res.Status != StatusReplaced || res.NewTakeID != "t3" {
		t.Fatalf("显式替换链应唯一指向 t3，得到 %+v", res)
	}
}

func TestCrossShotNotMatched(t *testing.T) {
	takes := []Take{
		{ID: "t1", ShotID: "s1", Version: 1, VideoHash: "vh1", AudioFingerprint: "af1"},
		{ID: "x1", ShotID: "s2", Version: 2, VideoHash: "vh1", AudioFingerprint: "af1"},
	}
	refs := []Reference{{ID: "a1", Kind: RefAudio, TakeID: "t1"}}
	rep := mustResolver(t, takes).Resolve(refs)
	if res := findRes(rep, "a1"); res.Status != StatusKept {
		t.Fatalf("跨镜头不应匹配，期望 kept，得到 %+v", res)
	}
}

func TestDuplicateTakeID(t *testing.T) {
	takes := []Take{
		{ID: "t1", ShotID: "s1", Version: 1},
		{ID: "t1", ShotID: "s1", Version: 2},
	}
	if _, err := NewResolver(takes); err == nil {
		t.Fatal("重复 take id 应报错")
	}
}
