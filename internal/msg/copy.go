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
		"msg.copyNotEncrypted":   {EN: "Warning: the backups are not encrypted, so no copy is made in the copy folder (copyPath). Turn on encryption with \"keys init\".", NL: "Waarschuwing: de back-ups zijn niet versleuteld, dus er wordt geen kopie gemaakt in de kopiemap (copyPath). Zet versleuteling aan met \"keys init\"."},
		"msg.copyDone":           {EN: "Copy in %[2]s: %[1]d folders copied.", NL: "Kopie in %[2]s: %[1]d mappen gekopieerd."},
		"msg.copyLater":          {EN: "Copy in %[2]s made; %[1]d older folders did not fit and follow another time.", NL: "Kopie in %[2]s gemaakt; %[1]d oudere mappen pasten niet en volgen een volgende keer."},
		"msg.copyFailed":         {EN: "No copy made: %s. The backup on the disk is fine.", NL: "Geen kopie gemaakt: %s. De back-up op de schijf is in orde."},
		"err.copyPlace":          {EN: "the copy folder %s cannot be used", NL: "de kopiemap %s kan niet gebruikt worden"},
		"err.copyNetwork":        {EN: "the copy folder %s is on the network; only a folder on this computer can hold the copy", NL: "de kopiemap %s staat op het netwerk; alleen een map op deze computer kan de kopie bevatten"},
		"err.copyOnDisk":         {EN: "the copy folder %s is on a backup disk; choose a folder on this computer", NL: "de kopiemap %s staat op een back-upschijf; kies een map op deze computer"},
		"err.copyMissing":        {EN: "the copy folder %s is not available (is that disk connected?)", NL: "de kopiemap %s is niet beschikbaar (is die schijf aangesloten?)"},
		"err.copyForeign":        {EN: "the copy folder %s holds other files; choose an empty folder or the folder of an earlier copy", NL: "de kopiemap %s bevat andere bestanden; kies een lege map of de map van een eerdere kopie"},
		"err.copySpace":          {EN: "not enough space in the copy folder: %s needed, %s free", NL: "te weinig ruimte in de kopiemap: %s nodig, %s vrij"},
		"err.copySpaceUnknown":   {EN: "the free space in the copy folder %s cannot be read", NL: "de vrije ruimte in de kopiemap %s kan niet gelezen worden"},
		"err.copyVerify":         {EN: "the copy of %s differs from the backup on the disk", NL: "de kopie van %s wijkt af van de back-up op de schijf"},
		"err.copyWrite":          {EN: "writing %s in the copy folder failed", NL: "schrijven van %s in de kopiemap is mislukt"},
		"err.copyRead":           {EN: "reading %s for the copy failed", NL: "lezen van %s voor de kopie is mislukt"},
		"err.copyRotate":         {EN: "removing old folders from the copy folder %s failed", NL: "verwijderen van oude mappen uit de kopiemap %s is mislukt"},
		"err.noCopyPath":         {EN: "no copy folder is set (copyPath); set one with \"config set copyPath <folder>\"", NL: "er is geen kopiemap ingesteld (copyPath); stel er een in met \"config set copyPath <map>\""},
		"err.notACopy":           {EN: "%s is not a copy made by USB Backup", NL: "%s is geen kopie die USB Backup heeft gemaakt"},
		"status.copy":            {EN: "Copy in %s: backups: %d, last copy %s, %s free", NL: "Kopie in %s: back-ups: %d, laatste kopie %s, %s vrij"},
		"status.copyMissing":     {EN: "Copy in %s: not available (%s)", NL: "Kopie in %s: niet beschikbaar (%s)"},
		"status.copyNeedsUpdate": {EN: "  The copy still holds backups for an old key: update it with \"keys rewrap --from-copy\".", NL: "  De kopie bevat nog back-ups voor een oude sleutel: werk hem bij met \"keys rewrap --from-copy\"."},
		"gui.copying":            {EN: "Making the copy, do not remove the disk", NL: "Kopie maken, schijf niet verwijderen"},
		"gui.copyFolder":         {EN: "Folder %d of %d", NL: "Map %d van %d"},
		"gui.doneNoCopy":         {EN: "Backup made, but no copy in the copy folder", NL: "Back-up gemaakt, maar geen kopie in de kopiemap"},
		"gui.footerCopy":         {EN: "Copy in %s: %d backups, last copy %s, %s free", NL: "Kopie in %s: %d back-ups, laatste kopie %s, %s vrij"},
		"gui.footerCopyMissing":  {EN: "Copy in %s: not available", NL: "Kopie in %s: niet beschikbaar"},
		"gui.copyPick":           {EN: "Choose copy folder…", NL: "Kopiemap kiezen…"},
		"gui.copyOff":            {EN: "Copy off", NL: "Kopie uit"},
		"gui.copyOffAsk":         {EN: "Stop making a copy? The copies that are there stay.", NL: "Geen kopie meer maken? De kopieën die er staan, blijven staan."},
		"gui.copyNone":           {EN: "No copy in a local folder", NL: "Geen kopie in een lokale map"},
		"gui.sourceDisk":         {EN: "USB disk", NL: "USB-schijf"},
		"gui.sourceCopy":         {EN: "Local copy", NL: "Lokale kopie"},
		"gui.copySlow":           {EN: "In a OneDrive folder, files that are only online are downloaded first; this can take a while.", NL: "In een OneDrive-map worden bestanden die alleen online staan eerst gedownload; dat kan even duren."},
		"err.diskNamedCopy":      {EN: "the disk %s has the name that stands for the copy folder after a key change; register it again with another name, or turn the copy off", NL: "de schijf %s heeft de naam die na een sleutelwissel voor de kopiemap staat; registreer hem opnieuw met een andere naam, of zet de kopie uit"},
		"help.manual":            {EN: "The manual: %s", NL: "De handleiding: %s"},
		"gui.btn.help":           {EN: "?", NL: "?"},
		"gui.tab.help":           {EN: "Help", NL: "Help"},
		"gui.noManual":           {EN: "The manual cannot be opened: %s", NL: "De handleiding kan niet geopend worden: %s"},
		"report.copy":            {EN: "Copy", NL: "Kopie"},
		"report.copied":          {EN: "copied:", NL: "gekopieerd:"},
		"report.copyRemoved":     {EN: "removed:", NL: "verwijderd:"},
		"dry.copy":               {EN: "Copy in %s: would copy %s.", NL: "Kopie in %s: zou %s kopiëren."},
		"dry.copyRemove":         {EN: "Would remove from the copy: %s.", NL: "Zou uit de kopie verwijderen: %s."},
		"dry.copyProblem":        {EN: "Copy in %s: %s.", NL: "Kopie in %s: %s."},
	})
}
