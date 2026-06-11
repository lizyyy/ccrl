// SPDX-License-Identifier: AGPL-3.0-only
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, version 3.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
// See the GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program. If not, see <https://www.gnu.org/licenses/>

package canal

import (
	"go.uber.org/zap"
)

// logDeadLetter logs a message that has permanently failed processing.
// It records only non-sensitive metadata (topic, partition, offset, key, error)
// to aid debugging without exposing database row contents.
func logDeadLetter(log *zap.Logger, topic string, partition, offset int, key []byte, attempts int, err error) {
	log.Error("dead letter: message permanently failed, skipping",
		zap.String("topic", topic),
		zap.Int("partition", partition),
		zap.Int64("offset", offset),
		zap.String("key", string(key)),
		zap.Int("attempts", attempts),
		zap.Error(err),
	)
}
