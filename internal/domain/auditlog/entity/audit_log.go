package entity

import "time"

// AuditLog menyimpan jejak aktivitas selektif (mutasi & error) untuk kebutuhan audit trail.
// Tabel bersifat append-only: tidak ada operasi update/delete dari aplikasi.
type AuditLog struct {
	ID         string    `gorm:"column:id;type:uniqueidentifier;primaryKey"`
	ActorID    *string   `gorm:"column:actor_id;type:uniqueidentifier;null;index:idx_audit_logs_actor"`
	Method     string    `gorm:"column:method;type:varchar(10);not null"`
	Endpoint   string    `gorm:"column:endpoint;type:varchar(500);not null"`
	StatusCode int       `gorm:"column:status_code;not null"`
	LatencyMs  int64     `gorm:"column:latency_ms;not null"`
	ClientIP   string    `gorm:"column:client_ip;type:varchar(64)"`
	UserAgent  string    `gorm:"column:user_agent;type:varchar(500)"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime;index:idx_audit_logs_created_at"`
}

// TableName memetakan entity ke tabel audit_logs.
func (AuditLog) TableName() string {
	return "AuditLogs"
}
