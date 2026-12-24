package metrics

import (
	"database/sql"

	"github.com/prometheus/client_golang/prometheus"
)

type dbPoolCollector struct {
	role    string
	db      *sql.DB
	maxOpen *prometheus.Desc
	open    *prometheus.Desc
	inUse   *prometheus.Desc
	idle    *prometheus.Desc
	waits   *prometheus.Desc
	waitSec *prometheus.Desc
}

// RegisterDBPool 注册某个 *sql.DB 的连接池状态采集器（role label 区分 logic/push 等角色，可重复安全注册）。
func RegisterDBPool(role string, db *sql.DB) {
	reg := Registry()
	if reg == nil || db == nil || role == "" {
		return
	}
	c := &dbPoolCollector{
		role: role, db: db,
		maxOpen: prometheus.NewDesc("im_db_pool_max_open", "MySQL 连接池最大打开连接数", []string{"role"}, nil),
		open:    prometheus.NewDesc("im_db_pool_open", "MySQL 当前打开连接数", []string{"role"}, nil),
		inUse:   prometheus.NewDesc("im_db_pool_in_use", "MySQL 当前使用中连接数", []string{"role"}, nil),
		idle:    prometheus.NewDesc("im_db_pool_idle", "MySQL 当前空闲连接数", []string{"role"}, nil),
		waits:   prometheus.NewDesc("im_db_pool_wait_count_total", "MySQL 连接池等待连接累计次数", []string{"role"}, nil),
		waitSec: prometheus.NewDesc("im_db_pool_wait_seconds_total", "MySQL 连接池等待连接累计秒数", []string{"role"}, nil),
	}
	_ = reg.Register(c) // 重复注册安全忽略
}

func (c *dbPoolCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.maxOpen
	ch <- c.open
	ch <- c.inUse
	ch <- c.idle
	ch <- c.waits
	ch <- c.waitSec
}

func (c *dbPoolCollector) Collect(ch chan<- prometheus.Metric) {
	s := c.db.Stats()
	ch <- prometheus.MustNewConstMetric(c.maxOpen, prometheus.GaugeValue, float64(s.MaxOpenConnections), c.role)
	ch <- prometheus.MustNewConstMetric(c.open, prometheus.GaugeValue, float64(s.OpenConnections), c.role)
	ch <- prometheus.MustNewConstMetric(c.inUse, prometheus.GaugeValue, float64(s.InUse), c.role)
	ch <- prometheus.MustNewConstMetric(c.idle, prometheus.GaugeValue, float64(s.Idle), c.role)
	ch <- prometheus.MustNewConstMetric(c.waits, prometheus.CounterValue, float64(s.WaitCount), c.role)
	ch <- prometheus.MustNewConstMetric(c.waitSec, prometheus.CounterValue, s.WaitDuration.Seconds(), c.role)
}
