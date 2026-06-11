/*
 * Copyright (c) 2021 yedf. All rights reserved.
 * Use of this source code is governed by a BSD-style
 * license that can be found in the LICENSE file.
 */

package dtmcli

import (
	"net/url"
	"testing"

	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/stretchr/testify/assert"
)

func TestTypes(t *testing.T) {
	err := dtmimp.CatchP(func() {
		MustGenGid("http://localhost:36789/api/no")
	})
	assert.Error(t, err)
	assert.Error(t, err)
	_, err = BarrierFromQuery(url.Values{})
	assert.Error(t, err)

}

func TestXaSqlTimeout(t *testing.T) {
	SetBarrierTableName(dtmimp.BarrierTableName) // just cover this func
}

func TestGetBarrierTableName(t *testing.T) {
	// When BarrierTableName is empty, should fall back to the global default
	bb := &BranchBarrier{}
	assert.Equal(t, dtmimp.BarrierTableName, bb.getBarrierTableName())

	// When BarrierTableName is set, should use the instance field
	customTable := "my_custom.barrier"
	bb.BarrierTableName = customTable
	assert.Equal(t, customTable, bb.getBarrierTableName())

	// Reset and verify fallback still works
	bb.BarrierTableName = ""
	assert.Equal(t, dtmimp.BarrierTableName, bb.getBarrierTableName())
}
