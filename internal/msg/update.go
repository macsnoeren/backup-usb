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

func init() {
	add(map[string]entry{
		"update.available":      {EN: "Version %s is available: %s", NL: "Versie %s is beschikbaar: %s"},
		"update.skipped":        {EN: "Version %s is available but was skipped: %s", NL: "Versie %s is beschikbaar maar overgeslagen: %s"},
		"update.upToDate":       {EN: "You have the latest version (%s).", NL: "Je hebt de nieuwste versie (%s)."},
		"update.unknown":        {EN: "Not checked yet (this is %s).", NL: "Nog niet gecontroleerd (dit is %s)."},
		"update.devBuild":       {EN: "This is a development build (%s); updates are not offered.", NL: "Dit is een ontwikkelversie (%s); updates worden niet aangeboden."},
		"update.disabled":       {EN: "Automatic update checks are off (updateCheck).", NL: "Automatisch controleren op updates staat uit (updateCheck)."},
		"update.hintWindows":    {EN: "Install it with \"usb-backup-cli update download\" or from the window.", NL: "Installeer hem met \"usb-backup-cli update download\" of vanuit het venster."},
		"update.hintManual":     {EN: "Download it from the release page and install it by hand.", NL: "Download hem van de releasepagina en installeer hem met de hand."},
		"update.hintPackage":    {EN: "Install it with your package manager, or from the release page.", NL: "Installeer hem met de pakketbeheerder, of vanaf de releasepagina."},
		"update.skipSaved":      {EN: "Version %s will not be offered again.", NL: "Versie %s wordt niet meer aangeboden."},
		"update.offline":        {EN: "the release page could not be reached", NL: "de releasepagina is niet bereikbaar"},
		"update.rateLimited":    {EN: "the release page refused the request for now; try again later", NL: "de releasepagina weigert het verzoek voorlopig; probeer het later opnieuw"},
		"update.noRelease":      {EN: "the repository has no release", NL: "de repository heeft geen release"},
		"update.badAnswer":      {EN: "the release page gave an answer that was refused", NL: "de releasepagina gaf een antwoord dat is geweigerd"},
		"update.signatureOK":    {EN: "The signature is valid for release %s; SHA256SUMS lists %d files.", NL: "De handtekening klopt voor release %s; SHA256SUMS noemt %d bestanden."},
		"update.wrongVersion":   {EN: "the signature on SHA256SUMS is for another release than the one it was published under", NL: "de handtekening op SHA256SUMS hoort bij een andere release dan waaronder hij is gepubliceerd"},
		"update.badSignature":   {EN: "the signature on SHA256SUMS does not match a release key of this program", NL: "de handtekening op SHA256SUMS hoort niet bij een releasesleutel van dit programma"},
		"update.noKey":          {EN: "this build has no release key and cannot check releases", NL: "deze versie heeft geen releasesleutel en kan releases niet controleren"},
		"update.badSums":        {EN: "SHA256SUMS is not a valid checksum list", NL: "SHA256SUMS is geen geldige lijst met controlesommen"},
		"update.badDownload":    {EN: "the downloaded setup does not match the signed checksums; nothing was installed", NL: "de gedownloade setup komt niet overeen met de ondertekende controlesommen; er is niets geïnstalleerd"},
		"update.noSetup":        {EN: "the release has no Windows setup with signed checksums", NL: "de release heeft geen Windows-setup met ondertekende controlesommen"},
		"update.manualDownload": {EN: "Version %s is available. Download and install it yourself from %s", NL: "Versie %s is beschikbaar. Download en installeer hem zelf vanaf %s"},
		"update.downloaded":     {EN: "Version %s was downloaded and verified: %s. Start it to install.", NL: "Versie %s is gedownload en gecontroleerd: %s. Start hem om te installeren."},
	})
}
