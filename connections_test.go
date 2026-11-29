package main

import (
	"encoding/json"
	"testing"
	"time"
)

// 从运行中的 meow /connections 抓取的真实响应样本（精简到 2 条），
// 验证结构定义和 meow 实际返回一致——尤其是 destinationIP 为 "None" 的情况。
const sampleConnectionsJSON = `{
  "uploadTotal": 257,
  "downloadTotal": 2179,
  "memory": 21262336,
  "connections": [
    {
      "id": "85936c46-eb49-4ad6-a81f-d34d4c49c5f6",
      "metadata": {
        "network": "tcp", "type": "Http",
        "sourceIP": "127.0.0.1", "destinationIP": "127.0.0.1",
        "sourcePort": 59269, "destinationPort": 7890,
        "host": "", "dnsMode": "normal", "process": "", "processPath": "",
        "sniffHost": "", "sourceGeoIP": [], "destinationGeoIP": []
      },
      "upload": 97, "download": 0,
      "start": "2026-11-29T10:41:48Z",
      "chains": ["DIRECT"], "rule": "IPCIDR", "rulePayload": "127.0.0.0/8"
    },
    {
      "id": "aaaabbbb-cccc-dddd-eeee-ffff00001111",
      "metadata": {
        "network": "tcp", "type": "Https",
        "sourceIP": "127.0.0.1", "destinationIP": "None",
        "sourcePort": 51000, "destinationPort": 443,
        "host": "www.youtube.com", "dnsMode": "normal", "process": "", "processPath": "",
        "sniffHost": "", "sourceGeoIP": [], "destinationGeoIP": []
      },
      "upload": 2944, "download": 3131,
      "start": "2026-11-29T10:42:01Z",
      "chains": ["🇭🇰 香港 | HKG 6", "✈️ 起飞", "🇭🇰 香港"], "rule": "DomainKeyword", "rulePayload": "youtube"
    }
  ]
}`

func TestConnectionsJSONParse(t *testing.T) {
	var data connectionsData
	if err := json.Unmarshal([]byte(sampleConnectionsJSON), &data); err != nil {
		t.Fatalf("parse real meow response: %v", err)
	}
	if len(data.Connections) != 2 {
		t.Fatalf("connections count = %d, want 2", len(data.Connections))
	}
	if data.Memory != 21262336 || data.UploadTotal != 257 {
		t.Errorf("totals parsed wrong: upload=%d memory=%d", data.UploadTotal, data.Memory)
	}
	c := data.Connections[1]
	if c.Metadata.Host != "www.youtube.com" || c.Metadata.DestinationIP != "None" {
		t.Errorf("metadata wrong: %+v", c.Metadata)
	}
	if len(c.Chains) != 3 || c.Rule != "DomainKeyword" || c.RulePayload != "youtube" {
		t.Errorf("connection fields wrong: %+v", c)
	}
}

func TestConnDisplayHelpers(t *testing.T) {
	var data connectionsData
	_ = json.Unmarshal([]byte(sampleConnectionsJSON), &data)
	a, b := data.Connections[0], data.Connections[1]

	if got := connTitle(a); got != "127.0.0.1 → 127.0.0.1:7890" {
		t.Errorf("connTitle(no host) = %q", got)
	}
	if got := connTitle(b); got != "127.0.0.1 → www.youtube.com" {
		t.Errorf("connTitle(host) = %q", got)
	}
	if got := connTypeLabel(b); got != "Https(TCP)" {
		t.Errorf("connTypeLabel = %q, want Https(TCP)", got)
	}
	if got := connTypeLabel(a); got != "Http(TCP)" {
		t.Errorf("connTypeLabel(direct) = %q", got)
	}
	if got := connNodeLabel(a); got != "DIRECT" {
		t.Errorf("connNodeLabel(direct) = %q", got)
	}
	if got := connNodeLabel(b); got != "🇭🇰 香港 | HKG 6" {
		t.Errorf("connNodeLabel(chain) = %q", got)
	}
}

func TestConnectionElapsedAndRelative(t *testing.T) {
	// 用当前时间生成 start，避免样例里的固定时间导致"几天前"。
	now := time.Now()
	starts := []string{
		now.Add(-10 * time.Second).UTC().Format(time.RFC3339),
		now.Add(-3 * time.Minute).UTC().Format(time.RFC3339),
		now.Add(-2 * time.Hour).UTC().Format(time.RFC3339),
		"not-a-time",
	}
	wantKeys := []string{"conn.time.seconds", "conn.time.minutes", "conn.time.hours", "conn.time.seconds"}
	for i, s := range starts {
		key, _ := connRelativeTime(connectionElapsed(s))
		if key != wantKeys[i] {
			t.Errorf("relative time for %q = %q, want %q", s, key, wantKeys[i])
		}
	}
}

func TestSortConnections(t *testing.T) {
	var data connectionsData
	_ = json.Unmarshal([]byte(sampleConnectionsJSON), &data)
	list := append([]connectionInfo(nil), data.Connections...)

	// 上传量：第 2 条 (2944) > 第 1 条 (97)
	sortConnections(list, connSortUpload)
	if list[0].ID != data.Connections[1].ID {
		t.Errorf("sort by upload: wrong first %q", list[0].ID)
	}
	// 下载量：第 2 条 (3131) > 第 1 条 (0)
	sortConnections(list, connSortDownload)
	if list[0].ID != data.Connections[1].ID {
		t.Errorf("sort by download: wrong first %q", list[0].ID)
	}
	// 时间：第 2 条 start 更晚，应排前面
	sortConnections(list, connSortTime)
	if list[0].ID != data.Connections[1].ID {
		t.Errorf("sort by time: wrong first %q", list[0].ID)
	}
}

func TestConnMatches(t *testing.T) {
	var data connectionsData
	_ = json.Unmarshal([]byte(sampleConnectionsJSON), &data)
	c := data.Connections[1]
	for _, q := range []string{"youtube", "127.0.0.1", "HKG", "DomainKeyword", ""} {
		if !connMatches(c, q) {
			t.Errorf("connMatches(%q) = false, want true", q)
		}
	}
	if connMatches(c, "nonexistent-domain-xyz") {
		t.Error("connMatches should be false for unrelated query")
	}
}
