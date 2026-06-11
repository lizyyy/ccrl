package sql

import (
	"strings"
	"testing"

	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/stretchr/testify/assert"
)

func TestBuildResetCronUpdateSQL(t *testing.T) {
	nextCronTime := "2024-01-01 00:00:00"
	nowTime := "2024-01-01 00:01:00"

	tests := []struct {
		driver string
		limit  int64
		// fragments that must appear in the generated SQL
		mustContain []string
		// fragments that must NOT appear
		mustNotContain []string
	}{
		{
			driver: dtmimp.DBTypeMysql,
			limit:  5,
			mustContain: []string{
				"UPDATE trans_global SET",
				"update_time='" + nowTime + "'",
				"next_cron_time > '" + nextCronTime + "'",
				"status in ('prepared', 'aborting', 'submitted')",
				"limit 5",
			},
			// MySQL uses direct LIMIT on UPDATE, not a subquery
			mustNotContain: []string{"select", "top"},
		},
		{
			driver: dtmimp.DBTypePostgres,
			limit:  10,
			mustContain: []string{
				"UPDATE trans_global SET",
				"update_time='" + nowTime + "'",
				"id in (select id from trans_global where",
				"next_cron_time > '" + nextCronTime + "'",
				"limit 10",
			},
			mustNotContain: []string{"top"},
		},
		{
			driver: dtmimp.DBTypeSQLServer,
			limit:  7,
			mustContain: []string{
				"UPDATE trans_global SET",
				"update_time='" + nowTime + "'",
				"id in (select top 7 id from trans_global where",
				"next_cron_time > '" + nextCronTime + "'",
			},
			// SQL Server uses TOP, not LIMIT
			mustNotContain: []string{"limit"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.driver, func(t *testing.T) {
			sql := buildResetCronUpdateSQL(tt.driver, nowTime, nextCronTime, tt.limit)
			lower := strings.ToLower(sql)
			for _, frag := range tt.mustContain {
				assert.Contains(t, lower, strings.ToLower(frag), "missing fragment: %s", frag)
			}
			for _, frag := range tt.mustNotContain {
				assert.NotContains(t, lower, strings.ToLower(frag), "unexpected fragment: %s", frag)
			}
		})
	}
}

func TestBuildResetCronCheckSQL(t *testing.T) {
	nextCronTime := "2024-01-01 00:00:00"

	tests := []struct {
		driver         string
		mustContain    []string
		mustNotContain []string
	}{
		{
			driver: dtmimp.DBTypeMysql,
			mustContain: []string{
				"SELECT 1 FROM trans_global",
				"next_cron_time > '" + nextCronTime + "'",
				"status in ('prepared', 'aborting', 'submitted')",
				"LIMIT 1",
			},
			mustNotContain: []string{"TOP"},
		},
		{
			driver: dtmimp.DBTypePostgres,
			mustContain: []string{
				"SELECT 1 FROM trans_global",
				"next_cron_time > '" + nextCronTime + "'",
				"LIMIT 1",
			},
			mustNotContain: []string{"TOP"},
		},
		{
			driver: dtmimp.DBTypeSQLServer,
			mustContain: []string{
				"SELECT TOP 1 1 FROM trans_global",
				"next_cron_time > '" + nextCronTime + "'",
			},
			mustNotContain: []string{"LIMIT"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.driver, func(t *testing.T) {
			sql := buildResetCronCheckSQL(tt.driver, nextCronTime)
			for _, frag := range tt.mustContain {
				assert.Contains(t, sql, frag, "missing fragment: %s", frag)
			}
			for _, frag := range tt.mustNotContain {
				assert.NotContains(t, sql, frag, "unexpected fragment: %s", frag)
			}
		})
	}
}
