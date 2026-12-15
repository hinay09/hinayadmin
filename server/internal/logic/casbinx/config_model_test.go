// 配置文件内嵌 casbin.model 的回归测试。
//
// 背景: config.docker.yaml / config.yaml.default 曾因合并失误在 casbin.model 里
// 拼入两套定义 (4 元域模型后又重复 3 元 model), casbin INI 解析后者覆盖前者,
// 而 loadRuleLines 恒按域化 4 列生成策略行 → Enforce 报 invalid policy size,
// 非平台超管全量 403 (平台超管走中间件旁路, 问题被掩盖)。三个配置文件的模型
// 必须始终是同一份域化模型。
package casbinx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/casbin/casbin/v2/model"
)

// extractCasbinModel 从 config yaml 文本提取 casbin.model 的 | 块 (按缩进边界,
// 免引 yaml 依赖 —— 模型块缩进固定为 4 空格)。
func extractCasbinModel(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	lines := strings.Split(string(raw), "\n")
	for i, ln := range lines {
		if strings.TrimSpace(ln) != "model: |" {
			continue
		}
		var b strings.Builder
		for _, body := range lines[i+1:] {
			if strings.TrimSpace(body) == "" {
				b.WriteString("\n")
				continue
			}
			if !strings.HasPrefix(body, "    ") {
				break // 缩进退出 = 块结束
			}
			b.WriteString(strings.TrimPrefix(body, "    "))
			b.WriteString("\n")
		}
		return b.String()
	}
	t.Fatalf("%s: casbin model block not found", path)
	return ""
}

func TestConfigFilesUseSingleDomainModel(t *testing.T) {
	for _, name := range []string{"config.yaml", "config.yaml.default", "config.docker.yaml"} {
		path := filepath.Join("..", "..", "..", "manifest", "config", name)
		text := extractCasbinModel(t, path)
		// 重复段定义 = 后者覆盖前者, 正是当年事故的根因形态
		if strings.Count(text, "[policy_definition]") != 1 ||
			strings.Count(text, "[matchers]") != 1 ||
			strings.Count(text, "[role_definition]") != 1 {
			t.Fatalf("%s: casbin.model 存在重复段定义 (会被后者覆盖)", name)
		}
		m, err := model.NewModelFromString(text)
		if err != nil {
			t.Fatalf("%s: model parse failed: %v", name, err)
		}
		p := m["p"]["p"]
		if p == nil || len(p.Tokens) != 4 || p.Tokens[1] != "p_dom" {
			t.Fatalf("%s: 期望域化 4 元 p (sub,dom,obj,act), 实际 %v", name, p)
		}
		gr := m["g"]["g"]
		if gr == nil || len(gr.Tokens) != 3 {
			t.Fatalf("%s: 期望域化 3 元 g (_,_,_), 实际 %v", name, gr)
		}
		// casbin 解析后属性点号归一化为下划线 (r.dom → r_dom)
		if !strings.Contains(m["m"]["m"].Value, "r_dom") {
			t.Fatalf("%s: matcher 未按域匹配 (缺 r.dom)", name)
		}
	}
}
