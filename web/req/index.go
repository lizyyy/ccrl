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

package req

import (
	"github.com/bangumi/server/internal/model"
	"github.com/bangumi/server/web/res"
)

type IndexBasicInfo struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type IndexAddSubject struct {
	SubjectID model.SubjectID `json:"subject_id"`
	IndexSubjectInfo
}

type IndexSubjectInfo struct {
	SortKey uint32 `json:"sort"`
	Comment string `json:"comment"`
}

type IndexSubjectReorderItem struct {
	SubjectID model.SubjectID `json:"subject_id"`
	SortKey   uint32          `json:"sort"`
}

type IndexSubjectBatchReorder struct {
	Subjects []IndexSubjectReorderItem `json:"subjects"`
}

func (r IndexSubjectBatchReorder) Validate() error {
	if len(r.Subjects) == 0 {
		return res.BadRequest("subjects is required")
	}
	seen := make(map[model.SubjectID]struct{}, len(r.Subjects))
	for _, item := range r.Subjects {
		if _, ok := seen[item.SubjectID]; ok {
			return res.BadRequest("duplicate subject_id")
		}
		seen[item.SubjectID] = struct{}{}
	}
	return nil
}
