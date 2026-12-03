package handler

import (
	"log"
	"time"

	"quantmind/internal/repository"

	"gorm.io/gorm"
)

// TsStockBasic stores 股票基础信息（供游资打板等模块查名称/代码）
type TsStockBasic struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	TsCode     string    `gorm:"size:20;uniqueIndex:idx_tsb_code" json:"ts_code"`
	Symbol     string    `gorm:"size:10" json:"symbol"`
	Name       string    `gorm:"size:50;index:idx_tsb_name" json:"name"`
	Area       string    `gorm:"size:20" json:"area"`
	Industry   string    `gorm:"size:50" json:"industry"`
	Market     string    `gorm:"size:20" json:"market"`
	ListDate   string    `gorm:"size:10" json:"list_date"`
	ListStatus string    `gorm:"size:5" json:"list_status"`
	IsHs       string    `gorm:"size:5" json:"is_hs"`
	ActName    string    `gorm:"size:100" json:"act_name"`
	CnSpell    string    `gorm:"size:50" json:"cnspell"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// AutoMigrateStockBasic migrates the stock_basic table and pre-loads data
func AutoMigrateStockBasic(db *gorm.DB) {
	db.AutoMigrate(&TsStockBasic{})
	log.Println("[StockBasic] Stock basic model migrated")

	// Pre-load stock basic list in background
	go ensureStockBasicList()
}

// ensureStockBasicList loads stock basic info
func ensureStockBasicList() {
	var count int64
	repository.DB.Model(&TsStockBasic{}).Count(&count)
	if count > 100 {
		return // Already have data
	}
	log.Println("[StockBasic] Loading stock_basic list...")
	fetchAndSaveStockBasic()
}

func fetchAndSaveStockBasic() {
	resp, err := callTushareAPI("stock_basic", map[string]string{
		"list_status": "L",
	}, "ts_code,symbol,name,area,industry,market,list_date,list_status,is_hs,act_name,cnspell")
	if err != nil {
		log.Printf("[StockBasic] stock_basic API error: %v", err)
		return
	}

	rows := tushareDataToMap(resp)
	if len(rows) == 0 {
		return
	}

	items := make([]TsStockBasic, 0, len(rows))
	for _, row := range rows {
		items = append(items, TsStockBasic{
			TsCode:     tsString(row, "ts_code"),
			Symbol:     tsString(row, "symbol"),
			Name:       tsString(row, "name"),
			Area:       tsString(row, "area"),
			Industry:   tsString(row, "industry"),
			Market:     tsString(row, "market"),
			ListDate:   tsString(row, "list_date"),
			ListStatus: tsString(row, "list_status"),
			IsHs:       tsString(row, "is_hs"),
			ActName:    tsString(row, "act_name"),
			CnSpell:    tsString(row, "cnspell"),
		})
	}

	tx := repository.DB.Begin()
	tx.Where("1 = 1").Delete(&TsStockBasic{})
	if err := tx.CreateInBatches(&items, 200).Error; err != nil {
		tx.Rollback()
		log.Printf("[StockBasic] stock_basic insert error: %v", err)
		return
	}
	tx.Commit()
	log.Printf("[StockBasic] Saved %d stock_basic records", len(items))
}
