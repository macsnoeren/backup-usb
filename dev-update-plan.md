# Plan: automatische updates en een modernere GUI

Dit plan hoort bij `docs/DESIGN.md` en `docs/tasks.md` en deelt twee wensen
op in kleine stappen die elk apart te bouwen, te testen en te committen zijn,
volgens de werkwijze in `CLAUDE.md` (test eerst, `make lint test
test-integration`, security-review, één commit per taak):

1. **Automatische updates** (fase 16): het programma kijkt op de
   GitHub-releasepagina (instelbaar in de GUI) of er een nieuwere versie is en
   vraagt de gebruiker die te installeren.
2. **Modernere GUI** (fase 17): het Windows-venster krijgt een eigentijdse
   vormgeving binnen de bestaande techniek (windigo, geen cgo).

Fase 16 gaat voor fase 17: de updater is kleiner, raakt beveiliging en kan
los van het uiterlijk worden uitgeleverd. Stap T17.1 (manifest) kan ook
eerder, want hij is op zichzelf nuttig.

## 1. Analyse van het project

### Wat er staat

- Go 1.26, zonder cgo; afhankelijkheden `filippo.io/age` en windigo (alleen
  GUI). Ongeveer 21.000 regels in `internal/`, met unit-, integratie-,
  e2e- en fuzz-tests die allemaal op Linux draaien (`make test`,
  `test-integration`, `test-e2e`, `security`).
- `usb-backup-cli` doet al het werk. De GUI (`internal/gui`, ~4.500 regels)
  start de CLI als kindproces met `--json-stream` en leest JSON-regels. Alles
  wat de GUI kan, kan de CLI ook; dat is een harde ontwerpregel.
- Instellingen (`usb-backup.json`) zijn ondertekend door de operator
  (Ed25519, `internal/sign`). Alleen wie het vault-wachtwoord kent, wijzigt ze.
  Nieuwe instellingen worden dus vanzelf "alleen voor de beheerder".
- Release: GoReleaser bij een tag maakt setup (NSIS), zip, deb, rpm, tar.gz en
  `SHA256SUMS`, ondertekend met cosign (sleutelloos via de GitHub
  Actions-identiteit). Windows-exe's zijn niet Authenticode-ondertekend (geen
  certificaat; SmartScreen waarschuwt). De setup stopt een lopend venster met
  `taskkill` en installeert eroverheen; configuratie en vault blijven staan.
- Versie: `-X main.version=<tag>`; lokale builds heten `dev` of
  `<describe>-dirty`, de e2e-binary `e2e-test`. De GUI controleert bij de
  start dat de CLI dezelfde versie heeft.
- GUI-tests: de logica zit in modellen en pure beslisfuncties
  (`model.go`, `tray.go`, `setup.go`) met tabeltests op Linux; de vensters
  zelf worden alleen gecompileerd. Een testbuild (`fakes`) met
  `USB_BACKUP_SCREENSHOTS` speelt elke toestand af en maakt PNG's voor de
  handleiding; de CI doet dat op `windows-latest`. Een test controleert dat de
  lijst schermen gelijk is aan de afbeeldingen in `docs/manual/manual.md`.

### Wat relevant is voor updates

- `DESIGN.md` zegt: "Het programma praat zelf nooit met een netwerk of
  cloud." Een updatecontrole is daar een bewuste uitzondering op en moet in
  het ontwerp als zodanig worden vastgelegd (uit te zetten, alleen de
  releasepagina, geen persoonsgegevens). Terzijde: de instelling
  `webhookUrl` bestaat in de config maar wordt nergens gebruikt; hij
  vervalt in T16.2b.
- De cosign-handtekening op `SHA256SUMS` is in het programma zelf niet te
  controleren zonder de Sigstore-bibliotheken (tientallen nieuwe modules,
  tegen de afhankelijkheidsregel). Daarom komt er een tweede, eenvoudige
  handtekening met Ed25519 uit de standaardbibliotheek, via het bestaande
  `internal/sign`, met de publieke sleutel ingebakken in de binary. Dat is
  geen eigen crypto: dezelfde primitieve die al voor config en registraties
  wordt gebruikt.
- `net/http` uit de standaardbibliotheek volstaat; er komt geen nieuwe
  module bij.
- De GitHub-API voor "nieuwste release" is
  `https://api.github.com/repos/<eigenaar>/<repo>/releases/latest`
  (prereleases en drafts zitten daar niet in; limiet 60 verzoeken per uur
  per IP zonder token, dus één keer per dag is ruim voldoende).
- Alles wat van het netwerk komt is onbetrouwbaar: groottes begrenzen,
  alleen `https`, alleen bekende hosts, handtekening controleren vóór iets
  wordt gebruikt, downloads eerst naar `.part`, hash vergelijken, dan
  hernoemen. Precies het patroon dat de schijfcode al volgt.
- Installeren vraagt beheerdersrechten (UAC door de setup zelf). De
  downloadmap is schrijfbaar voor de gebruiker, dus tussen controleren en
  starten mag het bestand niet verwisseld kunnen worden (TOCTOU): openen met
  een share-modus die schrijven en verwijderen weigert, hashen op de open
  handle en pas dan starten.

### Wat relevant is voor de GUI

- Het statusscherm is één venster met vaste posities (`ui.Dpi(x, y)`),
  standaardlettertype, een voortgangsbalk en één knop. De instellingen zijn
  een lijst knoppen die elk een eigen modaal venster openen; "Algemeen" is
  een ruwe sleutel/waarde-lijst met één invoerveld. Meldingen gaan vrijwel
  allemaal via `MessageBox`.
- Er is geen applicatiemanifest: geen common controls versie 6 (daarom de
  `showDropDowns`-truc voor keuzelijsten), geen per-monitor-DPI, geen
  `longPathAware`. `scripts/genicon` schrijft de `.syso` met het icoon zelf,
  dus een manifest toevoegen kan zonder nieuwe tool.
- windigo biedt wat nodig is voor een moderne vormgeving zonder cgo: GDI
  (`RoundRect`, `AlphaBlend`, `SetDIBitsToDevice`, `CreateFontIndirect`),
  owner-draw (`WM_DRAWITEM`, `WM_CTLCOLORSTATIC`, `WM_PAINT`),
  `TrackMouseEvent`, DWM-attributen (`DWMWA_USE_IMMERSIVE_DARK_MODE`,
  `DWMWA_WINDOW_CORNER_PREFERENCE`, `DWMWA_SYSTEMBACKDROP_TYPE`), uxtheme,
  lay-outankers (`LAY_*`), Tab- en TreeView-controls, `GetDpiForWindow`.
- Wat niet kan of niet past: Fyne (cgo), Wails/WebView2 (webview,
  afgevallen in het ontwerp), een eigen titelbalk (fragiel). Het venster
  blijft een gewoon Win32-venster, maar met eigen thema, typografie,
  pictogrammen, lay-out en één samenhangend instellingenvenster.
- Visueel testen kan alleen op Windows. De bestaande schermafbeeldingsmodus
  is de controle: elke GUI-stap werkt de lijst `Screens` bij, de CI-job maakt
  de PNG's, en de handleiding krijgt de nieuwe afbeeldingen. Alles wat
  rekent (thema, lay-out, pictogrammen, beslissingen) komt in pure Go en
  wordt op Linux getest, inclusief golden PNG's voor de pictogrammen.

## 2. Ontwerpbesluiten voor updates

| Onderwerp | Besluit |
| --- | --- |
| Waar | Netwerk en controle in de CLI (`internal/update`, commando `update`); de GUI toont en start alleen. Linux krijgt alleen `update check` (installeren doet de pakketbeheerder). |
| Instellingen (ondertekend, dus alleen de operator) | `updateCheck` (bool, standaard **aan**; besluit van de eigenaar, 2026-12-21) en `updateRepo` (standaard `https://github.com/macsnoeren/backup-usb`). Alleen `https://github.com/<eigenaar>/<repo>` wordt geaccepteerd; de API-URL wordt daaruit afgeleid, dus er is nooit een vrije URL. In een `fakes`-build wijst `USB_BACKUP_FAKE_UPDATE_API` naar een testserver. |
| Hoe vaak | Automatisch hooguit één keer per 24 uur (vaste constante), als het venster niet bezig is; `update check` met de hand altijd. Toestand in `usb-backup.update.json` in de logmap (niet ondertekend, onbetrouwbaar: beschadigd = genegeerd). |
| Wat wordt verstuurd | Alleen het HTTP-verzoek aan `api.github.com` met `User-Agent: usb-backup/<versie>` en `Accept: application/vnd.github+json`. Geen identificatie, geen instellingen, geen telemetrie. Offline of 403/429: stil (alleen logregel), nooit een foutvenster. |
| Versies | SemVer `vX.Y.Z[-pre]`. Een ontwikkelbuild (`dev`, `-dirty`, `e2e-test`) krijgt nooit een update aangeboden. Prereleases worden niet aangeboden (de API geeft alleen de nieuwste volwaardige release). |
| Echtheid | De release krijgt naast `SHA256SUMS.sig` (cosign) een `SHA256SUMS.ed25519`, gemaakt in de CI met een seed uit een secret. De publieke sleutel(s) staan in `internal/update/pubkeys.go`. Volgorde: sums en handtekening ophalen (klein), handtekening controleren, pas dan de setup downloaden en de SHA-256 vergelijken. Geen handtekening of fout: niets geïnstalleerd, melding met de releasepagina. |
| Downloaden | Alleen `USB-Backup-Setup.exe` (Windows amd64). Naar `%LOCALAPPDATA%\USB Backup\updates\`, eerst `.part`, grens 200 MiB en gelijk aan de opgegeven grootte, voortgang via `--json-stream`, annuleren laat niets achter. Windows arm64 en Linux: "handmatig", met de link. |
| Installeren | De GUI opent het gecontroleerde bestand met `GENERIC_READ` en alleen `FILE_SHARE_READ`, hasht het op de open handle, vergelijkt met de hash uit het downloadverslag en start het dan met `ShellExecuteExW` (de setup vraagt zelf UAC). Niet tijdens een back-up. Het venster sluit zichzelf netjes (pictogram weg) voordat de setup het zou stoppen. |
| Rollen | Instellen (aan/uit, repo) is operator; installeren mag elke gebruiker starten (UAC vraagt daarna om een beheerder). |
| Exitcodes | Geen nieuwe. Netwerkfouten vallen onder 11, een handtekening die niet klopt onder 12 (controle mislukt), verkeerd gebruik 64. |

## 3. Ontwerp voor de modernere GUI

Wat "modern" hier betekent, binnen windigo en zonder nieuwe afhankelijkheden:

- **Eén venster** voor de instellingen met navigatie links en pagina's rechts,
  in plaats van een knoppenlijst met losse modale vensters. Dialogen
  (wachtwoord, mapkiezer, bevestiging) blijven modaal.
- **Thema**: licht en donker volgens Windows (`AppsUseLightTheme`), accentkleur
  van Windows, donkere titelbalk en ronde hoeken via DWM (Windows 11; op
  Windows 10 vallen die attributen stil weg), hoog-contrastmodus respecteren
  (dan geen eigen kleuren).
- **Typografie en afstand**: Segoe UI Variable (terugval Segoe UI), een vaste
  typeschaal (kop 20 pt, tekst 10,5 pt, bijschrift 9 pt) en een raster van
  8 px, alles geschaald naar de DPI van het scherm.
- **Statuskaart**: groot getekend pictogram per toestand (USB-stekker, vinkje,
  waarschuwing, kruis, klok), kop en toelichting ernaast, een accentbalk in de
  kleur van de toestand, een dunne voortgangsbalk, en per schijf een kaartje
  met laatste back-up, vrije ruimte (met balkje) en gezondheid.
- **Knoppen**: primaire (accentkleur) en secundaire (omlijnd) knoppen met
  hover-, druk- en focusstatus; tandwiel en ? als pictogramknoppen.
- **Meldingen**: korte bevestigingen ("Opgeslagen en ondertekend") als
  tijdelijke strook in het venster in plaats van een MessageBox; fouten en
  vragen blijven een dialoog.
- **Formulieren**: "Algemeen" wordt een formulier per groep uit de
  instellingentabel (bronnen, schema, bewaren, kopie, meldingen) met passende
  controls; de ruwe sleutel/waarde-lijst blijft als "Geavanceerd".
- **Schaalbaar**: het venster is te vergroten; de lay-out is een pure functie
  van breedte, hoogte en DPI, dus testbaar.
- **Updatebanner**: een strook onder de titel met "Versie X is beschikbaar",
  knoppen Installeren, Later, Deze versie overslaan en Wat is er nieuw.

Wat bewust niet: WebView2 of een andere HTML-laag, een eigen titelbalk,
animaties behalve een draaiende indicator, een andere GUI-bibliotheek.

## 4. Stappen

Elke stap: eerst de test, dan de code; `make lint test test-integration`
(bij CLI-gedrag ook `make test-e2e`), beide cross-builds, `make security`,
checklist uit `CLAUDE.md`, één commit `T16.x: …` met `Security-review:`.
Fase 16 en de GUI-koppeling krijgen een notitie in
`docs/security-review.md`. Elke stap vinkt zichzelf af in `docs/tasks.md`.

### Fase 16 – Automatische updates

- [ ] **T16.0 Ontwerp bijwerken** `docs/DESIGN.md`: de scope-regel over
  netwerk krijgt de uitzondering; nieuwe sectie "Automatische updates" met de
  tabel uit §2; instellingentabel krijgt `updateCheck` en `updateRepo`;
  commandotabel krijgt `update`; "Release" noemt `SHA256SUMS.ed25519`.
  `docs/tasks.md`: fase 16 met deze stappen en de open punten uit §5.
  *Klaar als:* alleen documentatie gewijzigd; `make test` nog groen.

- [x] **T16.1 Versies vergelijken** `internal/update/version.go`:
  `Parse("v1.2.3-rc1")`, `Compare`, `IsRelease` (`dev`, `-dirty`,
  `e2e-test`, een hash of lege string zijn geen release). *Test eerst:*
  tabeltest met gelijke versies, hogere patch/minor/major, prerelease lager
  dan de release, `v`-voorvoegsel optioneel, ongeldige strings. *Klaar als:*
  elke rij slaagt; geen andere code geraakt.

- [x] **T16.2 Instellingen** `internal/config`: `updateCheck` (bool) en
  `updateRepo` (string) met standaardwaarden; validatie accepteert alleen
  `https://github.com/<eigenaar>/<repo>` (tekens `[A-Za-z0-9_.-]`, geen
  gebruikersnaam, query, fragment of extra pad; `.git` mag eraf);
  `update.APIURL(repo)` leidt de API-URL af. *Test eerst:* tabeltest met
  geldige en ongeldige repo's (http, andere host, `..`, `?`, `@`, hoofdletters
  in de host), `Keys()` bevat beide, `config set updateRepo` ondertekent.
  *Klaar als:* tests slagen; CHANGELOG meldt dat oudere versies een
  instellingenbestand met deze sleutels weigeren (zoals bij `trayIcon`).

- [x] **T16.2b `webhookUrl` verwijderen** (besluit van de eigenaar,
  2026-12-21). Let op: `config.Load` gebruikt `DisallowUnknownFields` en
  elk bestaand `usb-backup.json` bevat `"webhookUrl": ""`, dus het veld
  botweg schrappen laat elke bestaande installatie zijn (ondertekende)
  instellingen weigeren. Daarom in twee stappen: nu het veld in `Config`
  houden met `json:"webhookUrl,omitempty"` en een struct-tag `legacy:"true"`,
  zodat `Keys()`, `Get`/`Set`, de GUI en de validatie hem overslaan en een
  volgende `Save` hem niet meer schrijft; uit `docs/DESIGN.md` (tabel
  Meldingen), `validate.go` en de tests halen; CHANGELOG: "instelling
  `webhookUrl` vervallen, was nooit in gebruik". Het veld zelf verdwijnt in
  een latere release, als geen ondersteunde versie het nog schrijft.
  *Test eerst:* een bestaand bestand met `"webhookUrl": "x"` laadt zonder
  fout en zonder waarschuwing; `Keys()` bevat `webhookUrl` niet meer;
  `config set webhookUrl` geeft "unknown key"; na `Save` ontbreekt de sleutel
  in het bestand; de handtekening blijft kloppen (laden verandert niets aan
  het bestand). *Klaar als:* tests slagen; `grep -ri webhook` vindt alleen
  nog het struct-veld, zijn commentaar en de CHANGELOG-regel.

- [x] **T16.3 Releasegegevens lezen** `internal/update/github.go`:
  `ParseRelease([]byte) (Release, error)` uit het GitHub-JSON (`tag_name`,
  `html_url`, `prerelease`, `draft`, `assets[].name/browser_download_url/
  size`). Grenzen: hoogstens 1 MiB, 100 assets, namen zonder `/` of `\`,
  URL's alleen `https` op `github.com`, `api.github.com`,
  `objects.githubusercontent.com` en `release-assets.githubusercontent.com`.
  *Test eerst:* golden `testdata/update/release.json` (echte, ingekorte
  respons), misvormd JSON, te groot, vreemde host, prerelease/draft
  gemarkeerd; fuzztest `FuzzParseRelease` toegevoegd aan `scripts/fuzz.sh`.
  *Klaar als:* alles slaagt; fuzz 30 s zonder panic.

- [x] **T16.4 `update check`** `internal/update/client.go`: `Client` met
  `http.Client` (time-out 15 s, redirects alleen naar de hosts uit T16.3,
  hoogstens 3), `Check(ctx, current)` geeft `Result{Current, Latest,
  Available, URL, Assets, Checked}`; 304 via opgeslagen ETag, 403/429 worden
  `ErrRateLimited`. Toestandsbestand `usb-backup.update.json` in de logmap
  (`LastCheck`, `ETag`, `Latest`, `SkipVersion`), geschreven via `.part` en
  hernoemen, gelezen met `fsx.OpenRegular` en een grens van 64 KiB;
  beschadigd wordt genegeerd. CLI `update check [--auto] [--json]`: zonder
  `--auto` altijd; met `--auto` alleen als `updateCheck` aan staat en de
  laatste controle ouder is dan 24 uur, anders het opgeslagen resultaat
  zonder netwerk. In de `fakes`-build vervangt `USB_BACKUP_FAKE_UPDATE_API`
  de API-URL (dan mag `http://127.0.0.1`). *Test eerst (integration,
  `httptest`):* nieuwer, gelijk, ouder, prerelease niet aangeboden, 403,
  304 met ETag, misvormd, te groot, redirect naar vreemde host geweigerd,
  ontwikkelbuild geeft "onbekende versie", `--auto` respecteert de
  instelling en het interval, toestandsbestand beschadigd wordt genegeerd.
  *e2e:* echte binary met `USB_BACKUP_FAKE_UPDATE_API`, `update check --json`.
  *Klaar als:* alle tests slagen; `help update` beschrijft de vlaggen;
  msg-sleutels in `internal/msg/update.go` (EN en NL).

- [x] **T16.5 Handtekening op SHA256SUMS** `internal/sign`: nieuwe purpose
  `release`. `scripts/genreleasekey` (maakt een seed, schrijft hem 0600 naar
  een bestand en drukt de publieke sleutel in hex af). `scripts/signrelease`
  (leest de seed uit `RELEASE_SIGNING_SEED`, nooit uit een argument, en
  schrijft `<bestand>.ed25519` als één base64-regel). `internal/update/sums.go`:
  `ParseSums` (formaat van `sha256sum`, grens 64 KiB, namen zonder pad) en
  `VerifySums(data, sig, keys)`. `internal/update/pubkeys.go`: lijst
  publieke sleutels (hex) met een placeholder tot de eigenaar de echte heeft
  gemaakt. `.goreleaser.yaml`: tweede `signs`-regel die `go run
  ./scripts/signrelease` aanroept; `release.yml` geeft het secret door; op
  een tag zonder secret faalt de release (bewust). README: hoe je
  `SHA256SUMS` met `usb-backup-cli update verify <sums> <sig>` controleert.
  *Test eerst:* ondertekenen en controleren met een testseed uit
  `testdata/keys`; één gewijzigd teken geweigerd; andere sleutel geweigerd;
  `ParseSums` op goede en kwade invoer plus `FuzzParseSums`; test dat de
  ingebakken sleutels 32 bytes zijn en niet gelijk aan de testsleutels;
  `scripts/signrelease` zonder seed geeft exitcode 64 zonder iets te
  schrijven. *Klaar als:* alles slaagt; `goreleaser check` slaagt.

  **Werkwijze voor de eigenaar (eenmalig, vóór de eerste release met
  updater; besluit 2026-12-21):**
  1. Op een vertrouwde pc, niet in de repository:
     `go run ./scripts/genreleasekey -out ~/usb-backup-release.seed`. Het
     script maakt 32 bytes uit `crypto/rand`, schrijft ze als hex met
     rechten 0600 en drukt alleen de publieke sleutel (64 hextekens) af.
     De seed is het geheim: wie hem heeft kan een update ondertekenen die
     elke installatie accepteert. Bewaar hem in een wachtwoordmanager en
     verwijder het bestand daarna (`shred -u`).
  2. Zet de publieke sleutel in `internal/update/pubkeys.go` en commit.
     Dat is geen geheim; hij staat in elke binary.
  3. In GitHub: Settings → Secrets and variables → Actions → New repository
     secret, naam `RELEASE_SIGNING_SEED`, waarde de hexregel uit stap 1.
     `release.yml` geeft hem alleen aan de signeerstap door als
     omgevingsvariabele; hij komt nooit in een argument of log (GitHub
     maskeert hem bovendien in de uitvoer).
  4. Controle vóór de eerste echte release: `goreleaser release --snapshot
     --clean` met `RELEASE_SIGNING_SEED` gezet maakt lokaal
     `SHA256SUMS.ed25519`; daarna
     `usb-backup-cli update verify dist/SHA256SUMS dist/SHA256SUMS.ed25519`
     moet de handtekening goedkeuren en met één gewijzigd teken weigeren.
     Sinds T16.10 staat de versie in de handtekening: GoReleaser geeft de
     tag door als `RELEASE_TAG` en de workflow controleert met `signrelease
     -pubkey` dat het secret bij een sleutel in `pubkeys.go` hoort.
  5. Zonder secret faalt de release-workflow op de signeerstap met een
     duidelijke melding (exitcode 64). Zo verschijnt er nooit een release
     die de updater niet kan controleren.
  6. Sleutel kwijt of gelekt: nieuwe sleutel maken (stap 1–3), toevoegen
     als tweede regel in `pubkeys.go`, release uitbrengen; installaties die
     die release hebben kennen beide sleutels. Een gelekte sleutel wordt
     daarna uit de lijst gehaald; installaties van vóór de nieuwe release
     moeten dan handmatig bijgewerkt worden, want zij vertrouwen alleen de
     oude sleutel. Daarom: de seed nooit op de CI-runner of in de repo.

- [x] **T16.6 `update download`** `internal/update/download.go`: alleen
  Windows (elders melding met de releasepagina; arm64 zonder setup ook).
  Volgorde: resultaat van `check` (of vers), assets `SHA256SUMS`,
  `SHA256SUMS.ed25519` en `USB-Backup-Setup.exe` zoeken; sums en handtekening
  ophalen en controleren; setup streamend naar
  `%LOCALAPPDATA%\USB Backup\updates\USB-Backup-Setup-<versie>.exe.part`
  (exclusief aangemaakt), grens 200 MiB en precies de opgegeven grootte,
  SHA-256 tijdens het schrijven, voortgang als `progress`-events, `Sync`,
  vergelijken, hernoemen; annuleren of fout verwijdert de `.part`;
  achtergebleven `.part` en setups van andere versies worden bij de start
  opgeruimd; een compleet bestand met de juiste hash wordt niet opnieuw
  gedownload. Verslag `{"version","path","sha256","size"}`. *Test eerst
  (integration, `httptest` met de assets, downloadmap in `t.TempDir()` via
  een Env-haak):* goed pad; verkeerde hash geweigerd en niets achtergelaten;
  foute handtekening stopt vóór de grote download; setup ontbreekt in de
  sums; te groot; annuleren laat geen `.part` achter; bestaand goed bestand
  wordt hergebruikt. *Klaar als:* tests slagen; `--json-stream` werkt met de
  nep-CLI-tests van `internal/gui`.

- [x] **T16.7 Setup veilig starten (GUI)** `internal/gui/updatelaunch_windows.go`:
  bestand openen met `GENERIC_READ` en alleen `FILE_SHARE_READ`, hashen op de
  handle, vergelijken met de hash uit het verslag, `ShellExecuteExW` met het
  pad als enig argument (geen shell), wachten tot het proces bestaat, dan het
  venster netjes sluiten (pictogram weg). Pure delen apart: `CanInstall(view,
  busy, platform, hasSetup)` en `VerifyFile(f *os.File, sha256)` (op Linux te
  testen met een gewoon bestand). *Test eerst:* tabeltest `CanInstall` (niet
  tijdens back-up, niet in het `--settings`-proces, niet op arm64/Linux);
  `VerifyFile` goed en gewijzigd. *Klaar als:* bouwt voor Windows amd64 en
  arm64; handmatige test in `docs/handmatige-tests.md`.

- [x] **T16.8 GUI: banner en instellingen** `internal/gui/update.go` (pure):
  `UpdateInfo{Version, URL, Path, Manual}`, `Banner{Text, Buttons}`,
  `OfferUpdate(info, skip, view, now, last)` beslist of de banner komt
  (niet voor een overgeslagen versie, niet tijdens een run, niet in
  schermafbeeldingsmodus, niet in het `--settings`-proces). Venster: strook
  onder de titel met Installeren (alleen als er een setup is), Later, Deze
  versie overslaan (`update skip <versie>`), Wat is er nieuw (opent de
  `html_url`, alleen `https://github.com/…`). Automatische controle 10 s na
  de start en daarna elke 6 uur via een timer zolang het venster (achter het
  pictogram) draait, altijd via `update check --auto`, alleen als het venster
  niet bezig is. Instellingen: nieuwe sectie **Updates** (operator) met vinkje
  `updateCheck`, veld `updateRepo` met Opslaan, knop **Nu controleren**
  (zonder wachtwoord) en de laatste controle. msg-sleutels EN/NL.
  `Screens` krijgt `status-update`; de handleiding de afbeelding. *Test
  eerst:* tabeltests voor `OfferUpdate` en de bannertekst; `TestScreensMatch
  Manual` blijft groen. *Klaar als:* bouwt voor Windows; schermafbeelding in
  de CI-artefacten.

- [x] **T16.9 Linux, documentatie en afronding** `update check` als tekst op
  Linux ("Versie X is beschikbaar: <link>. Installeer hem met de
  pakketbeheerder."), `update verify` voor handmatige controle, man-page,
  `help`, README-sectie "Updates", handleiding sectie 11 "Updates" (met
  schermafbeelding), CHANGELOG onder Unreleased, `docs/handmatige-tests.md`
  (echte controle tegen GitHub, offline zonder foutvenster, installeren met
  UAC, arm64-melding, banner Later/Overslaan). *Test eerst:* golden van de
  tekstuitvoer; `TestScreensMatchManual`; de test die elke handleidings-
  afbeelding controleert. *Klaar als:* alles groen; `make manual` werkt.

- [x] **T16.10 Security-review fase 16** Aparte reviewagent over de diff van
  T16.1–T16.9 met de checklist: alleen `https` en vaste hosts, elke grootte
  begrensd, handtekening vóór download, hash vóór hernoemen, TOCTOU bij het
  starten, geen shell, geen geheimen in logs of JSON (de seed komt alleen uit
  een omgevingsvariabele in de CI), toestandsbestand onbetrouwbaar,
  foutafhandeling bij `Sync`, `Close` en hernoemen, geen nieuwe module.
  *Klaar als:* notitie in `docs/security-review.md`; elk punt opgelost met
  een test, of onder "Open punten".
  *Uitkomst (2026-12-22):* één middelzwaar punt, de handtekening bond de
  versie niet (een oude, echt ondertekende release opnieuw gepubliceerd
  onder een nieuwe tag zou als "nieuw" worden geïnstalleerd), opgelost door
  de versie mee te ondertekenen (`version vX.Y.Z` als eerste regel van
  `SHA256SUMS.ed25519`, GoReleaser geeft de tag door als `RELEASE_TAG`;
  `update verify` neemt optioneel de versie). Verder: time-out van 15 s gold
  voor de hele setup-download (nu alleen voor de headers, plus een
  stilte-waakhond per lezing); te lange ETag liet een geslaagde controle
  falen (wordt nu vergeten); onbetrouwbare tekst onbegrensd in fouten (nu
  64 tekens); reparse points bij het starten; `CanInstall` opnieuw na de
  download; 5xx en te groot antwoord zijn exitcode 11; aanhalingstekens en
  haken geweigerd in URL's; `signrelease -pubkey` en een controle in de
  workflow dat het secret bij een ingebakken sleutel hoort; `Quiet`
  verwijderd. Notitie in `docs/security-review.md`.

### Fase 17 – Modernere GUI (Windows)

- [x] **T17.0 Ontwerpnotitie GUI** `docs/DESIGN.md` "Grafische interface" en
  "Techniek": de richtlijnen uit §3 (één instellingenvenster, thema, typografie,
  statuskaart, knoppen, meldingen, schaalbaar) en wat bewust niet komt.
  `docs/tasks.md`: fase 17. *Klaar als:* alleen documentatie.

- [x] **T17.1 Manifest in de `.syso`** `scripts/genicon` schrijft naast het
  icoon een `RT_MANIFEST` (id 1): `dpiAwareness` PerMonitorV2, common
  controls 6.0, `supportedOS` Windows 10/11, `longPathAware`. De CLI krijgt
  hetzelfde manifest (long paths; DPI is daar onschadelijk). De
  `showDropDowns`-truc blijft tot de handmatige test bevestigt dat v6 hem
  overbodig maakt. *Test eerst:* `genicon`-test leest de `.syso` terug, vindt
  de manifestresource en parseert de XML (`encoding/xml`); `make icon` levert
  byte-gelijke bestanden (bestaande test). *Klaar als:* bouwt voor Windows
  amd64 en arm64; handmatige test: keuzelijsten en themed controls.
  *Uitkomst (2026-12-22):* gebouwd zonder DPI-element: windigo zet zelf
  systeem-DPI en zou met een panic stoppen als die aanroep door het manifest
  mislukt; niet te testen op Linux. Zie "Open punten" in `docs/tasks.md`
  (vraag aan de eigenaar om een proefbuild op Windows).

- [x] **T17.2 Themapakket (pure Go)** `internal/gui/theme`: `Palette`
  (achtergrond, kaart, tekst, secundaire tekst, accent, succes, waarschuwing,
  fout, rand) voor licht, donker en hoog contrast; `Scale` (typeschaal, raster
  8, straal 8) met `Px(dpi)`; `ForState(State) Color`; `Colorref`.
  *Test eerst:* contrastverhouding tekst/achtergrond ≥ 4,5:1 voor elk palet
  (WCAG-formule), elke toestand heeft een kleur, `Px` schaalt lineair, hoog
  contrast gebruikt alleen systeemkleuren. *Klaar als:* 100% dekking van het
  pakket; nog niets in het venster gebruikt het.

- [x] **T17.3 Licht, donker en vensterrand** `theme_windows.go`: lezen van
  `AppsUseLightTheme` (register), accentkleur (`DwmGetColorizationColor`),
  hoog contrast (`SystemParametersInfo`); `DWMWA_USE_IMMERSIVE_DARK_MODE`,
  `DWMWA_WINDOW_CORNER_PREFERENCE` rond, optioneel Mica achter een constante;
  achtergrond en labels via `WM_ERASEBKGND`/`WM_CTLCOLORSTATIC`;
  `WM_SETTINGCHANGE` ("ImmersiveColorSet") en `WM_THEMECHANGED` tekenen
  opnieuw. Schermafbeeldingsmodus: `USB_BACKUP_SCREENSHOT_THEME=dark` maakt
  donkere varianten (`<naam>-dark.png`, niet in de handleidingstest).
  *Test eerst:* pure `Detect(light, highContrast, accent) Palette` tabeltest.
  *Klaar als:* bouwt; donkere en lichte schermafbeeldingen in het
  CI-artefact.

- [x] **T17.4 Lettertypen** `fonts_windows.go`: Segoe UI Variable met
  terugval Segoe UI, per rol (kop, tekst, bijschrift, knop) op de DPI van het
  venster, `WM_SETFONT` op elke control, opnieuw bij `WM_DPICHANGED`.
  *Test eerst:* pure `FontSpec(role, dpi)` geeft hoogte, gewicht en naam
  (tabeltest op 96/144/192 DPI). *Klaar als:* bouwt; schermafbeeldingen tonen
  de nieuwe typografie.

- [x] **T17.5 Lay-out als functie, schaalbaar venster** `layout.go`:
  `StatusLayout(w, h, dpi) Rects` met minimummaat; venster krijgt
  `WS_THICKFRAME` en `WS_MAXIMIZEBOX`, `WM_GETMINMAXINFO`, `WM_SIZE` zet de
  controls met `DeferWindowPos`, `WM_DPICHANGED` neemt de voorgestelde rect
  en vernieuwt lettertypen. *Test eerst:* invarianten (geen overlap, alles
  binnen het venster, groeit mee, minimum gerespecteerd) en golden van de
  rects op drie DPI's. *Klaar als:* bouwt; handmatige test: slepen en
  verplaatsen tussen schermen met andere schaal.

- [x] **T17.6 Statuskaart met pictogrammen** Tekenprimitieven uit
  `scripts/genicon/draw.go` verhuizen naar `internal/draw` (genicon blijft
  werken); `internal/gui/glyph`: USB-stekker, vinkje, waarschuwing, kruis,
  klok, draaiende indicator (8 frames), op 4× getekend en verkleind. Venster:
  kaart als child `ui.Control` met dubbel gebufferde `WM_PAINT`, pictogram via
  `SetDIBitsToDevice`/`AlphaBlend`, accentbalk in de toestandkleur, kop en
  toelichting ernaast. *Test eerst:* golden PNG per pictogram en per palet
  (`-update`), test dat elke `State` een pictogram heeft. *Klaar als:*
  bouwt; `status-*`-schermafbeeldingen vernieuwd en in de handleiding.

- [x] **T17.7 Moderne knoppen** Owner-draw primaire en secundaire knoppen
  (`BS_OWNERDRAW`, `WM_DRAWITEM`, hover via `TrackMouseEvent`, ingedrukt,
  focusring, uitgeschakeld, `RoundRect`); tandwiel en ? als pictogramknoppen
  met glyphs uit T17.6; in hoog contrast de standaardknoppen. *Test eerst:*
  pure `ButtonColors(kind, state, palette)` tabeltest. *Klaar als:* bouwt;
  Enter en Escape werken nog in elke dialoog (bestaande handmatige test).

- [x] **T17.8 Voortgang en schijfkaartjes** Dunne voortgangsbalk in
  accentkleur (eigen control), draaiende indicator bij onbepaalde voortgang;
  de voettekst wordt een rij kaartjes: per schijf naam, laatste back-up,
  vrije ruimte met balkje, gezondheidsbadge, plus een kaartje voor de kopie.
  Het model geeft `FooterItems []FooterItem` naast de bestaande tekst (de
  tekst blijft voor het pictogram bij de klok). *Test eerst:* items uit een
  `StatusReport` (één en meer schijven, kopie ontbreekt), bestaande
  footertests blijven groen. *Klaar als:* bouwt; schermafbeeldingen.

- [ ] **T17.9 Meldingen in het venster** `Toast{Text, Kind, Until}` in het
  model met `Expire(now)`; strook onderin die na 4 s verdwijnt, voor
  "Opgeslagen en ondertekend", "Nu controleren: geen update" en dergelijke;
  fouten en vragen blijven een dialoog. `operator.report` gebruikt de toast
  voor `okText`. *Test eerst:* tabeltest `Expire`, tekst per soort.
  *Klaar als:* bouwt; geen informatieve MessageBox meer in de instellingen.

- [ ] **T17.10 Instellingen in één venster** Schil met navigatie links
  (owner-drawn lijst) en een inhoudsvlak; per subtaak verhuist één sectie
  van modaal venster naar pagina (child `ui.Control`), met dezelfde
  CLI-aanroepen en zonder gedragswijziging; de modale code verdwijnt zodra de
  pagina klaar is; de sessietime-out sluit het hele venster. Volgorde:
  T17.10a Algemeen, b Schijven, c Sleutels, d Bladeren en herstellen,
  e Updates, f Logboek en taal, g Over en Help. Per pagina een
  `…Layout(w, h, dpi)` met dezelfde invarianten als T17.5. *Test eerst:*
  lay-outtests per pagina; pure `NavItems(keysState, platform)` (welke
  secties zichtbaar zijn). *Klaar als:* per subtaak bouwt het, de
  `settings-*`-schermafbeelding is vernieuwd en de handmatige test uit
  `docs/handmatige-tests.md` voor die sectie staat erbij.

- [ ] **T17.11 Algemeen als formulier** Groepen uit de instellingentabel:
  Bronnen (lijst, Toevoegen/Verwijderen, uitsluitingen per bron), Schema
  (keuzelijst), Bewaren (getallen met UpDown), Schijven (vinkjes en
  wachttijd), Kopie (map, knoppen), Meldingen (taal, pictogram bij de klok,
  starten bij inloggen, updates); "Geavanceerd" houdt de ruwe lijst voor de
  rest. Elke wijziging gaat via `config set` en geeft een toast; een
  validatiefout markeert het veld. *Test eerst:* pure `Fields(cfg) []Field`
  (elke sleutel precies één keer, type klopt met `reflect`) en
  `FieldFor(err)` (koppelt een `Validate`-fout aan een veld). *Klaar als:*
  bouwt; schermafbeelding; handmatige test: elke groep opslaan.

- [ ] **T17.12 Bladeren en herstellen** Mappenboom (TreeView) links in de
  pagina, bestandenlijst met vinkjes (`LVS_EX_CHECKBOXES`, zoals het ontwerp
  vroeg) en broodkruimelpad; zoekveld met directe filtering op de geladen
  lijst; dezelfde `list`- en `restore`-aanroepen. *Test eerst:* pure
  `Breadcrumb(path)`, `TreeFrom(entries)` en `Selection(items)` tabeltests.
  *Klaar als:* bouwt; schermafbeelding; handmatige test: los bestand
  terugzetten naar het bureaublad.

- [ ] **T17.13 Eerste installatie als wizard** De flow uit `firstSetup`
  (wachtwoord → break-glass → bronmap → schijf → klaar) als stappen in de
  nieuwe schil, met voortgang bovenaan en Terug/Volgende; de verplichte
  bevestiging van de break-glass-sleutel blijft. *Test eerst:* pure
  `Wizard` toestandsmachine (geen stap over te slaan, Terug kan niet voorbij
  de break-glass-bevestiging). *Klaar als:* bouwt; schermafbeelding per
  stap; handmatige test op een pc zonder sleutels.

- [ ] **T17.14 Toegankelijkheid en afronding** Tabvolgorde, zichtbare
  focus, Enter/Escape, hoog contrast, toegankelijke namen (venstertekst) op
  eigen controls, toetsenbord voor de navigatie; definitieve set
  schermafbeeldingen (licht en donker) gecommit; handleiding, README en
  CHANGELOG bijgewerkt; `docs/handmatige-tests.md` compleet; korte notitie
  in `docs/security-review.md` (GUI-koppeling: geen geheimen in toasts of
  schermafbeeldingen, wachtwoordvelden onveranderd). *Klaar als:* alles
  groen in de CI, inclusief de schermafbeeldingsjob.

## 5. Open punten en besluiten

Besloten door de eigenaar op 2026-12-21: punt 1, 2, 4 en 7. De rest zijn
voorstellen die gelden tot iemand anders beslist.

1. **Standaard van `updateCheck`: aan** (besluit). De ontwerpregel "nooit
   netwerk" wordt "alleen de updatecontrole, uit te zetten door de
   operator". Geen vraag bij de eerste start; de instelling staat zichtbaar
   onder Updates.
2. **Releasesleutel** (besluit): de eigenaar maakt één keer met
   `scripts/genreleasekey` een sleutelpaar, zet de seed als secret
   `RELEASE_SIGNING_SEED` in GitHub en de publieke sleutel in
   `internal/update/pubkeys.go`, vóór de eerste release met updater. Een
   release op een tag zonder secret faalt. Rotatie: nieuwe sleutel erbij in
   de lijst, oude pas weg als geen ondersteunde versie hem nog nodig heeft.
   De stappen staan uitgeschreven bij T16.5.
3. **Versie in de User-Agent:** `usb-backup/<versie>` vertelt GitHub welke
   versie controleert. Voorstel: accepteren en documenteren.
4. **Na het installeren** (besluit): het venster start niet vanzelf
   opnieuw; de afrondpagina van de setup biedt dat aan (en start dan, zoals
   nu al, verhoogd). Een stille installatie met herstart als gewone
   gebruiker vraagt een aanpassing van het NSIS-script (starten via
   `explorer.exe`); later.
5. **Windows arm64:** er is geen setup voor arm64, dus daar alleen een melding
   met de link. Een arm64-setup is een aparte wens.
6. **Mica/ronde hoeken:** alleen Windows 11; op Windows 10 blijft het venster
   vlak. Voorstel: accepteren.
7. **`webhookUrl` vervalt** (besluit): nooit gebouwd, wordt verwijderd in
   T16.2b. Niet in één keer uit de struct, omdat bestaande ondertekende
   instellingenbestanden de sleutel bevatten en `DisallowUnknownFields` ze
   dan zou weigeren; zie de stap.
8. **Afhankelijkheden:** geen nieuwe module in beide fasen; alleen `net/http`
   en `crypto/ed25519` uit de standaardbibliotheek erbij.
