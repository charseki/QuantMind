package handler

// stock_search.go —— 股票「代码 / 名称」搜索（严格校验）
//
// 平台里所有需要输入股票代码的地方都走这里：
//   - 输入 6 位数字：按代码精确匹配（且必须是在市股票 list_status='L'）
//   - 输入文字：先精确名称，再前缀，最后包含，最多返回 10 条
// exact=true 表示前端输入可以直接用于查询（代码命中或名称完全一致）。

import (
	"net/http"
	"regexp"
	"strings"

	"quantmind/internal/repository"
	"quantmind/pkg/response"

	"github.com/gin-gonic/gin"
)

var stockCodePattern = regexp.MustCompile(`^\d{6}$`)

// SearchStock GET /api/market/stock-search?q=xxx
func (h *Handler) SearchStock(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	items := []gin.H{}
	if q == "" {
		response.Success(c, gin.H{"items": items, "exact": false})
		return
	}

	type row struct {
		Symbol string
		Name   string
		Market string
	}
	var rows []row

	if stockCodePattern.MatchString(q) {
		repository.DB.Raw(
			"SELECT symbol, name, COALESCE(market,'') AS market FROM ts_stock_basics "+
				"WHERE list_status = 'L' AND symbol = ? LIMIT 1", q).Scan(&rows)
	} else {
		// 1) 名称完全一致
		repository.DB.Raw(
			"SELECT symbol, name, COALESCE(market,'') AS market FROM ts_stock_basics "+
				"WHERE list_status = 'L' AND name = ? LIMIT 10", q).Scan(&rows)
		if len(rows) == 0 && len([]rune(q)) >= 2 {
			// 2) 前缀匹配
			repository.DB.Raw(
				"SELECT symbol, name, COALESCE(market,'') AS market FROM ts_stock_basics "+
					"WHERE list_status = 'L' AND name LIKE ? ORDER BY LENGTH(name) ASC LIMIT 10", q+"%").Scan(&rows)
		}
		if len(rows) == 0 && len([]rune(q)) >= 2 {
			// 3) 包含匹配
			repository.DB.Raw(
				"SELECT symbol, name, COALESCE(market,'') AS market FROM ts_stock_basics "+
					"WHERE list_status = 'L' AND name LIKE ? ORDER BY LENGTH(name) ASC LIMIT 10", "%"+q+"%").Scan(&rows)
		}
	}

	exact := false
	for _, r := range rows {
		if r.Symbol == q || r.Name == q {
			exact = true
			break
		}
	}

	for _, r := range rows {
		items = append(items, gin.H{"code": r.Symbol, "name": r.Name, "market": r.Market})
	}
	if len(rows) == 0 {
		c.JSON(http.StatusOK, gin.H{"code": 0, "message": "success", "data": gin.H{"items": items, "exact": false, "not_found": true}})
		return
	}
	response.Success(c, gin.H{"items": items, "exact": exact})
}
