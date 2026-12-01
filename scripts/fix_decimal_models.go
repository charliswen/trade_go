//go:build ignore

// fix_decimal_models 用于在 goctl 生成 MySQL Model 代码后，自动将 DECIMAL 字段被默认映射成的
// float64 批量改写为 github.com/shopspring/decimal.Decimal，确保资金与费率模型绝对零浮点。
// 由 Makefile 的 gen-model 目标自动调用，并由 CI 流水线强制巡检。
package main

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// 匹配结构体中带有 db 标签的 float64 字段声明。
var floatFieldRe = regexp.MustCompile(`(\s+)float64(\s+` + "`db:" + `)`)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: go run scripts/fix_decimal_models.go <model_dir>...")
		os.Exit(1)
	}

	totalFiles := 0
	for _, dir := range os.Args[1:] {
		matches, err := filepath.Glob(filepath.Join(dir, "*_gen.go"))
		if err != nil {
			fmt.Fprintf(os.Stderr, "glob %s: %v\n", dir, err)
			os.Exit(1)
		}
		for _, path := range matches {
			changed, err := processFile(path)
			if err != nil {
				fmt.Fprintf(os.Stderr, "process %s: %v\n", path, err)
				os.Exit(1)
			}
			if changed {
				totalFiles++
			}
		}
	}
	fmt.Printf("fix_decimal_models: converted DECIMAL float64 -> decimal.Decimal in %d files\n", totalFiles)
}

// processFile 扫描并替换单个 *_gen.go 文件中的 float64 字段，自动补齐 shopspring/decimal 导入并格式化代码。
func processFile(path string) (bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	src := string(raw)
	if !floatFieldRe.MatchString(src) {
		return false, nil
	}

	updated := floatFieldRe.ReplaceAllString(src, `${1}decimal.Decimal${2}`)
	if !strings.Contains(updated, `"github.com/shopspring/decimal"`) {
		updated = strings.Replace(
			updated,
			`"github.com/zeromicro/go-zero/core/stores/builder"`,
			"\"github.com/shopspring/decimal\"\n\t\"github.com/zeromicro/go-zero/core/stores/builder\"",
			1,
		)
	}

	formatted, err := format.Source([]byte(updated))
	if err != nil {
		return false, fmt.Errorf("gofmt %s: %w", path, err)
	}
	if bytes.Equal(raw, formatted) {
		return false, nil
	}
	return true, os.WriteFile(path, formatted, 0o644)
}
