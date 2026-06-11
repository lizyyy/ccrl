/*
 * Copyright (c) 2021 yedf. All rights reserved.
 * Use of this source code is governed by a BSD-style
 * license that can be found in the LICENSE file.
 */

package test

import (
	"database/sql"
	"fmt"
	"testing"

	"github.com/dtm-labs/dtm/client/dtmcli"
	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/dtm-labs/dtm/dtmutil"
	"github.com/dtm-labs/dtm/test/busi"
	"github.com/dtm-labs/logger"
	"github.com/stretchr/testify/assert"
)

// BarrierModel barrier model for gorm
type BarrierModel struct {
	dtmutil.ModelBase
	dtmcli.BranchBarrier
}

// TableName gorm table name
func (BarrierModel) TableName() string { return dtmimp.BarrierTableName }

func TestBaseSqlDB(t *testing.T) {
	asserts := assert.New(t)
	db := dtmutil.DbGet(busi.BusiConf)
	barrier := &dtmcli.BranchBarrier{
		TransType: "saga",
		Gid:       "gid2",
		BranchID:  "branch_id2",
		Op:        dtmimp.OpAction,
		BarrierID: 1,
	}
	db.Must().Exec(fmt.Sprintf("insert into %s(trans_type, gid, branch_id, op, barrier_id, reason) values('saga', 'gid1', 'branch_id1', 'action', '01', 'saga')", dtmimp.BarrierTableName))
	tx, err := db.ToSQLDB().Begin()
	asserts.Nil(err)
	err = barrier.Call(tx, func(tx *sql.Tx) error {
		logger.Debugf("rollback gid2")
		return fmt.Errorf("gid2 error")
	})
	asserts.Error(err, fmt.Errorf("gid2 error"))
	dbr := db.Model(&BarrierModel{}).Where("gid=?", "gid1").Find(&[]BarrierModel{})
	asserts.Equal(dbr.RowsAffected, int64(1))
	dbr = db.Model(&BarrierModel{}).Where("gid=?", "gid2").Find(&[]BarrierModel{})
	asserts.Equal(dbr.RowsAffected, int64(0))
	barrier.BarrierID = 0
	err = barrier.CallWithDB(db.ToSQLDB(), func(tx *sql.Tx) error {
		logger.Debugf("submit gid2")
		return nil
	})
	asserts.Nil(err)
	dbr = db.Model(&BarrierModel{}).Where("gid=?", "gid2").Find(&[]BarrierModel{})
	asserts.Equal(dbr.RowsAffected, int64(1))
}

// TestQueryPreparedCustomTable verifies that QueryPrepared reads from the custom
// barrier table when BranchBarrier.BarrierTableName is set, instead of always
// reading from the global default table.
func TestQueryPreparedCustomTable(t *testing.T) {
	asserts := assert.New(t)
	db := dtmutil.DbGet(busi.BusiConf)
	sqldb := db.ToSQLDB()

	customTable := "dtm_barrier.barrier_custom"
	// Create the custom barrier table with the same schema.
	// Use a different unique constraint name to avoid conflicts.
	switch busi.BusiConf.Driver {
	case "postgres":
		db.Must().Exec(fmt.Sprintf(
			`create table if not exists %s(
				id bigint NOT NULL DEFAULT NEXTVAL('dtm_barrier.barrier_seq'),
				trans_type varchar(45) default '',
				gid varchar(128) default '',
				branch_id varchar(128) default '',
				op varchar(45) default '',
				barrier_id varchar(45) default '',
				reason varchar(45) default '',
				create_time timestamp DEFAULT now(),
				update_time timestamp DEFAULT now(),
				CONSTRAINT uniq_barrier_custom unique(gid, branch_id, op, barrier_id)
			)`, customTable))
	default: // mysql
		db.Must().Exec(fmt.Sprintf(
			`create table if not exists %s(
				id bigint(22) PRIMARY KEY AUTO_INCREMENT,
				trans_type varchar(45) default '',
				gid varchar(128) default '',
				branch_id varchar(128) default '',
				op varchar(45) default '',
				barrier_id varchar(45) default '',
				reason varchar(45) default '',
				create_time datetime DEFAULT now(),
				update_time datetime DEFAULT now(),
				key(create_time), key(update_time),
				UNIQUE key uniq_barrier_custom(gid, branch_id, op, barrier_id)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`, customTable))
	}
	defer db.Must().Exec(fmt.Sprintf("drop table if exists %s", customTable))

	gid := "gid_custom_table_test"

	// QueryPrepared with custom table: should insert into and select from the custom table.
	barrier := &dtmcli.BranchBarrier{
		TransType:        "msg",
		Gid:              gid,
		BranchID:         dtmimp.MsgDoBranch0,
		Op:               dtmimp.MsgDoOp,
		BarrierTableName: customTable,
		DBType:           busi.BusiConf.Driver,
	}
	err := barrier.QueryPrepared(sqldb)
	// First call: the INSERT succeeds (no prior record), reason=rollback is found → ErrFailure
	asserts.ErrorIs(err, dtmcli.ErrFailure)

	// Verify the record was written to the custom table
	var count int
	sqldb.QueryRow(fmt.Sprintf("select count(*) from %s where gid=?", customTable), gid).Scan(&count)
	asserts.Equal(1, count, "record should exist in custom barrier table")

	// Verify the record was NOT written to the default barrier table
	sqldb.QueryRow(fmt.Sprintf("select count(*) from %s where gid=?", dtmimp.BarrierTableName), gid).Scan(&count)
	asserts.Equal(0, count, "record should NOT exist in default barrier table")

	// Verify default table still works: QueryPrepared with empty BarrierTableName
	// should use the global default table.
	defaultGid := "gid_default_table_test"
	defaultBarrier := &dtmcli.BranchBarrier{
		TransType: "msg",
		Gid:       defaultGid,
		BranchID:  dtmimp.MsgDoBranch0,
		Op:        dtmimp.MsgDoOp,
		DBType:    busi.BusiConf.Driver,
	}
	err = defaultBarrier.QueryPrepared(sqldb)
	asserts.ErrorIs(err, dtmcli.ErrFailure)
	// Verify the record was written to the default table
	sqldb.QueryRow(fmt.Sprintf("select count(*) from %s where gid=?", dtmimp.BarrierTableName), defaultGid).Scan(&count)
	asserts.Equal(1, count, "record should exist in default barrier table when BarrierTableName is empty")
}

func TestBaseHttp(t *testing.T) {
	resp, err := dtmcli.GetRestyClient().R().SetQueryParam("panic_string", "1").Post(busi.Busi + "/TestPanic")
	assert.Nil(t, err)
	assert.Contains(t, resp.String(), "panic_string")
	resp, err = dtmcli.GetRestyClient().R().SetQueryParam("panic_error", "1").Post(busi.Busi + "/TestPanic")
	assert.Nil(t, err)
	assert.Contains(t, resp.String(), "panic_error")
}
