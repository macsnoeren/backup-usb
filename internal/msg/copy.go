// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Maurice Snoeren
//
// This file is part of USB Backup.
//
// USB Backup is free software: you can redistribute it and/or modify it under
// the terms of the GNU General Public License as published by the Free Software
// Foundation, either version 3 of the License, or (at your option) any later
// version.
//
// USB Backup is distributed in the hope that it will be useful, but WITHOUT ANY
// WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR A
// PARTICULAR PURPOSE. See the GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License along with
// USB Backup. If not, see <https://www.gnu.org/licenses/>.

package msg

// Texts of the copy in a local folder (copyPath).
func init() {
	add(map[string]entry{
		"msg.copyNotEncrypted": {EN: "Warning: the backups are not encrypted, so no copy is made in the copy folder (copyPath). Turn on encryption with \"keys init\".", NL: "Waarschuwing: de back-ups zijn niet versleuteld, dus er wordt geen kopie gemaakt in de kopiemap (copyPath). Zet versleuteling aan met \"keys init\"."},
	})
}
