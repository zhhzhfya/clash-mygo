package main

import (
	"strings"
	"testing"
)

func TestPatchYAMLTopLevel(t *testing.T) {
	yaml := "allow-lan: true\nport: 7890\nproxies:/n    - name: test\n      port: 443\nport: 9999\n"
	// 替换已存在的顶层字段（只改第一处顶层，嵌套 port 不动）
	got := patchYAMLTopLevel(yaml, "port", "7892")
	if !strings.Contains(got, "port: 7892") {
		t.Errorf("顶层 port 未替换:\n%s", got)
	}
	if !strings.Contains(got, "      port: 443") {
		t.Errorf("嵌套 port 被误改:\n%s", got)
	}
	// 不存在则追加
	got = patchYAMLTopLevel(yaml, "socks-port", "7891")
	if !strings.HasSuffix(got, "socks-port: 7891") {
		t.Errorf("新字段未追加:\n%s", got)
	}
	// 布尔与数组
	got = patchYAMLTopLevel("ipv6: null\n", "ipv6", yamlBool(true))
	if !strings.Contains(got, "ipv6: true") {
		t.Errorf("bool 替换失败: %q", got)
	}
	got = patchYAMLTopLevel("mode: rule\n", "skip-auth-prefixes", yamlStringList([]string{"10.0.0.0/8", "1.2.3.0/24"}))
	if !strings.Contains(got, `["10.0.0.0/8", "1.2.3.0/24"]`) {
		t.Errorf("数组替换失败: %q", got)
	}
}

func TestYamlStringListEmpty(t *testing.T) {
	if got := yamlStringList(nil); got != "[]" {
		t.Errorf("empty list = %q, want []", got)
	}
}
