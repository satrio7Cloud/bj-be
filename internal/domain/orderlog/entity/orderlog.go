package entity

import "time"

type OrderLog struct {
	ID        string    `gorm:"column:ID;type:uniqueidentifier;primaryKey;default:NEWID()"`
	OrderID   string    `gorm:"column:OrderID;type:uniqueidentifier;not null;index:idx_order_logs_order_id"`
	AdminID   *string   `gorm:"column:AdminID;type:uniqueidentifier;null;index:idx_order_logs_admin_id"`
	OldStatus string    `gorm:"column:OldStatus;type:varchar(50)"`
	NewStatus string    `gorm:"column:NewStatus;type:varchar(50);not null"`
	Notes     string    `gorm:"column:Notes;type:varchar(max)"`
	CreatedAt time.Time `gorm:"column:CreatedAt;autoCreateTime;index:idx_order_logs_created_at"`
}

func (OrderLog) TableName() string {
	return "OrderLogs"
}
