# USB Backup – ontwerp

Nov 22, 2026 · @Maurice

## Doel en scope

Eén losse `usb-backup.exe` maakt bij het inpluggen van een back-upschijf automatisch een gecontroleerde zip van `C:\Data`. Zijn er meer schijven, dan komen die om de beurt: de schijf die het langst niet gebruikt is, is de volgende. Het resultaat verschijnt op het scherm.

Wat erin zit:

- Twee programma's in Go, cross-compiled vanaf Linux: `usb-backup-cli` doet het werk (Windows en Linux), `usb-backup` is de GUI (Windows)
- Start automatisch bij het inpluggen van een geregistreerde schijf, of gepland via Taakplanner of cron
- Meerdere bronmappen met elk een tag; per bronmap een zip in een weekmap (ISO-week, instelbaar)
- Versleuteling met age, post-quantum, met een operationele sleutel in een vault en een break-glass-sleutel
- SHA-256 per bestand en per zip, volledige controle na het schrijven, en een index om te bladeren en losse bestanden te herstellen
- Schijfherkenning met ID-bestand en serienummers, ondertekend door de operator, net als de instellingen
- Rollen: gebruiker (alleen inpluggen), operator (vault-wachtwoord), noodherstel (break-glass)
- Rotatie: standaard 25 mappen per schijf; sleutelrotatie met opnieuw inpakken van bestaande back-ups
- Optioneel een kopie van alle (versleutelde) back-ups in een lokale map, bijvoorbeeld op een tweede harde schijf of in een map die met OneDrive synchroniseert, met een eigen bewaartermijn
- Een handleiding met schermafbeeldingen, te openen vanuit het programma
- Installers: setup voor Windows, deb, rpm en tar.gz voor Linux

Wat er niet in zit: een systeemimage om Windows terug te zetten, incrementele back-ups en back-ups naar netwerk of cloud. Het programma praat zelf nooit met een netwerk of cloud, met één bewuste uitzondering: de controle op een nieuwe versie bij de releasepagina op GitHub (zie Automatische updates), die de operator kan uitzetten. Een synchronisatieprogramma zoals OneDrive mag de lokale kopie wel meenemen. Versleuteling staat bij de open vragen.

## Architectuur

Het programma is in Go 1.24+ geschreven en gebruikt alleen de standaardbibliotheek. De Windows-API wordt via `syscall` aangeroepen (kernel32, user32), zonder cgo. Daardoor levert `GOOS=windows go build` vanaf elk platform één exe op. Met `-H windowsgui` opent er geen consolevenster.

Alles wat Windows-specifiek is, zit in `_windows.go`-bestanden met een stub ernaast (`_other.go`). Zo draait de kernlogica (zip, controle, rotatie) ook in tests op Linux en macOS, met mappen als nep-USB-schijven.

| Pakket | Verantwoordelijkheid | Platform |
| --- | --- | --- |
| `cmd/usb-backup` | Subcommando's (`run`, `verify`, `status`, `install`, `uninstall`, `version`), vlaggen en exitcodes; zonder argument verschijnt de installatievraag. Hieruit komen beide exe's | alle |
| `internal/config` | Standaardwaarden, optioneel `usb-backup.json` in de configuratiemap (Windows C:\\ProgramData\\USB Backup, Linux /etc/usb-backup of \~/.config/usb-backup); vlaggen gaan voor | alle |
| `internal/week` | ISO-week via `time.ISOWeek()`, dan jaar, week en het juiste label | alle |
| `internal/archive` | Zip schrijven (`archive/zip`, zip64), SHA-256 tijdens het schrijven, manifest | alle |
| `internal/verify` | Zip opnieuw openen, alles uitpakken naar `io.Discard`, CRC-32 en SHA-256 vergelijken; gebruikt door `run` en `verify` | alle |
| `internal/rotate` | Weekmappen vinden, sorteren, de oudste verwijderen | alle |
| `internal/lock` | Er draait maar één back-up tegelijk (benoemde mutex `Global\UsbBackup`) | windows + stub |
| `internal/volume` | Schijven op label zoeken; type, vrije ruimte, bestandssysteem, gezondheid | windows + stub |
| `internal/ui` | Meldingen via `MessageBoxW`, of tekst en JSON naar stdout | windows + stub |
| `internal/task` | Taken registreren (USB-, dagelijkse en wekelijkse trigger) met `schtasks` en een XML-definitie | windows + stub |
| `internal/logx` | Logboek in de configuratiemap, plus een rapport per back-up | alle |

## Back-upflow

Bij elke aansluiting doorloopt `usb-backup.exe run` deze stappen. De schijfkeuze volgt de beurt (zie Om de beurt).

&#91;embedded content: back-upflow · 10 stappen, 5 uitwegen\]

Geen enkele uitweg aan de rechterkant verwijdert iets. Oude weekmappen gaan pas weg als de nieuwe zip volledig is uitgepakt en elke hash klopt.

### Om de beurt

- Elk aantal schijven kan. Aan de beurt is de schijf waarop het langst geleden een back-up is gemaakt; een nog nooit gebruikte schijf gaat voor. Is nog niets bekend, dan mag elke schijf beginnen.
- `schedule` bepaalt hoe vaak: `day`, `isoWeek` (standaard) en `month` geven de beurt één keer per dag, week of maand door. Tot die tijd ververst dezelfde schijf zijn back-up; een andere schijf wordt geweigerd met "de back-up staat al op BACKUP1, daarna BACKUP2". `insert` maakt bij elk insteken een eigen map en geeft de beurt elke keer door. Er start niets op tijd: alleen insteken of het venster openen start een back-up.
- De kalender bepaalt de volgorde niet: een gemiste periode of week 53 slaat geen schijf over en gebruikt er geen twee keer achter elkaar.
- De pc onthoudt de beurt in `usb-backup.turns.json` in de logmap (een back-up draait zonder beheerdersrechten), met een volgnummer in plaats van de klok. Het bestand is niet ondertekend: het bepaalt alleen de volgorde van geregistreerde schijven. Ontbreekt het of is het beschadigd, dan wordt elke schijf geaccepteerd, zodat er nooit een back-up door uitvalt.
- Een proefrun, een mislukte back-up en een run van één bronmap (`--tag`) gebruiken de beurt niet op.

## Indeling op de USB-schijf

Elke week krijgt een eigen map met één zip en de hashbestanden die erbij horen. Een zip heet pas `data.zip` als de controle geslaagd is.

```
X:\
└─ Backup\
   ├─ disk-id.json            ID van deze schijf (zie Schijfherkenning)
   ├─ laatste-backup.txt      tijdstip van de laatste geslaagde back-up
   ├─ 2026\
   │  ├─ 47\
   │  │  ├─ Data.zip.age             één zip per bronmap, genoemd naar zijn tag
   │  │  ├─ Data.zip.age.sha256
   │  │  ├─ Boekhouding.zip.age
   │  │  ├─ Boekhouding.zip.age.sha256
   │  │  └─ rapport.txt              per tag: tijden, aantallen, status
   │  └─ 49\ …
   └─ 2027\ …
```

Elke bronmap krijgt een korte tag (letters, cijfers, - en \_), en die tag wordt de bestandsnaam. Een weekmap telt pas als geslaagd als alle zips daarin gecontroleerd zijn. Mislukt één bronmap, dan blijven de andere zips staan, wordt de week als mislukt gemeld en wordt er niets geroteerd.

- **Zip:** Deflate, met zip64 automatisch boven 4 GB of 65.535 bestanden. Bestanden die al gecomprimeerd zijn (jpg, png, mp4, mov, zip, 7z, rar, docx, xlsx, pptx) worden opgeslagen zonder compressie (Store). Dat scheelt veel tijd.
- **Inhoud:** paden met `/` en de UTF-8-vlag, zodat namen met accenten goed blijven. Lege mappen komen erin als map-entries. De wijzigingsdatum van elk bestand blijft bewaard.
- **Manifest in de zip:** als laatste entry komt `_backup/manifest.sha256` erin. Zo blijft de zip ook op zichzelf controleerbaar als hij ergens anders naartoe gekopieerd wordt.
- **Tijdelijke naam:** er wordt eerst naar `data.zip.part` geschreven, en dat wordt pas na een geslaagde controle hernoemd. Een tweede back-up in dezelfde week vervangt de oude zip dus pas als de nieuwe goed is.
- **Hashformaat:** `<sha256>  <pad>`, compatibel met `sha256sum -c`. Handmatig controleren kan op Windows met `certutil -hashfile data.zip SHA256` of `Get-FileHash`.

## Schijfherkenning

Een schijf wordt herkend aan een ID-bestand op de schijf, samen met hardwarekenmerken die op de pc geregistreerd staan. Het label is alleen nog een naam voor mensen. Dit is belangrijk omdat de rotatie mappen verwijdert: dat mag nooit gebeuren op een willekeurige stick die toevallig BACKUP1 heet.

### Kenmerken

| Kenmerk | Uitgelezen met | Verandert bij | Rol |
| --- | --- | --- | --- |
| ID-bestand `Backup\disk-id.json` (willekeurige UUID) | Bestand lezen | Verwijderen of formatteren | Hoofdsleutel |
| Volume-serienummer | `GetVolumeInformationW` | Formatteren | Moet kloppen |
| Partitie-GUID (GPT) of disk signature (MBR) | `IOCTL_DISK_GET_PARTITION_INFO_EX` | Opnieuw partitioneren | Moet kloppen |
| Hardware-serienummer van de USB-schijf | `IOCTL_STORAGE_QUERY_PROPERTY` | Ander apparaat | Moet kloppen als het er is. Goedkope sticks hebben soms geen of geen uniek serienummer |
| Label | `GetVolumeInformationW` | Hernoemen | Alleen weergave |

### Registreren

`usb-backup-cli enroll E: --name BACKUP1` doet drie dingen:

1. Het schrijft `Backup\disk-id.json` met een nieuwe UUID, als verborgen en alleen-lezen bestand.
2. Het leest de serienummers en de partitie-ID uit.
3. Het slaat alles op in `usb-backup.disks.json` in de configuratiemap.

```
{
  "name": "BACKUP1",
  "id": "3f9c2b1e-7a4d-4e8b-9c21-5d6e7f8a9b0c",
  "volumeSerial": "A41C-77E2",
  "partitionId": "{6b1f0c3e-2d4a-4f5b-8e9c-1a2b3c4d5e6f}",
  "hardwareSerial": "575834314131383436",
  "enrolled": "2026-11-22"
}
```

Verder zijn er `usb-backup-cli disks`, dat geregistreerde en aangesloten schijven naast elkaar toont, en `usb-backup-cli forget BACKUP1`. Welke schijven meedoen in de beurt komt zo uit de registratie, niet uit het label.

### Ondertekening door de operator

Registraties en instellingen worden ondertekend met een apart ondertekeningssleutelpaar van de operator. Zo kan een gewone gebruiker geen schijf toevoegen en geen instellingen veranderen, ook niet door bestanden op de pc aan te passen.

| Sleutelpaar | Doel | Privésleutel | Publieke sleutel |
| --- | --- | --- | --- |
| Versleuteling (age, post-quantum) | Back-ups versleutelen en ontsleutelen | Vault (operationeel) en kluis (break-glass) | `usb-backup.recipients` |
| Ondertekening (Ed25519) | Registraties, instellingen en ID-bestanden ondertekenen | Vault, naast de operationele sleutel | `usb-backup.signing.pub` in de configuratiemap |

- **Wat wordt ondertekend:** `usb-backup.disks.json` (de registratielijst), `usb-backup.json` (de instellingen, inclusief bronmappen en bewaartermijn), en elk `disk-id.json` op een USB-schijf. Het ID-bestand bevat dan naast de UUID ook de serienummers van die schijf, met de handtekening erover.
- **Bij elke run:** eerst worden de handtekeningen van instellingen en registratielijst gecontroleerd met de publieke sleutel. Klopt er een niet, dan stopt het programma met een melding "instellingen zijn gewijzigd zonder beheerder" en exitcode 7. Daarna wordt de schijf gecontroleerd: handtekening van het ID-bestand, UUID in de lijst, serienummers gelijk.
- **Ondertekenen gebeurt alleen** in het operatorscherm of met `enroll`, `forget` en `config set`, allemaal na het vault-wachtwoord.
- **Ed25519 en niet post-quantum:** een handtekening wordt bij elke run vers gecontroleerd en kan ook vervangen worden door opnieuw te ondertekenen. Een quantumcomputer die later komt, kan oude handtekeningen dus niet misbruiken voor back-ups die al bestaan. Overstappen naar ML-DSA kan later, zodra dat in de Go-standaardbibliotheek zit.
- **Grens:** wie adminrechten heeft op de pc, kan ook de publieke sleutel vervangen en alles opnieuw ondertekenen. De configuratiemap krijgt daarom rechten zodat alleen beheerders erin mogen schrijven (op Linux eigenaar root, modus 0644). De ondertekening beschermt tegen gewone gebruikers en per ongeluk gewijzigde bestanden, niet tegen een beheerder met kwade bedoelingen.
- **Break-glass:** met de break-glass-sleutel kan een nieuwe vault met een nieuw ondertekeningssleutelpaar worden gemaakt. Daarna moeten de schijven opnieuw worden geregistreerd.

### Controle bij elke run

- **Toegestaan:** alleen als het ID-bestand er is en de UUID bekend is, volume-serienummer en partitie-ID kloppen, en het hardware-serienummer klopt (als dat bij registratie is vastgelegd).
- **ID-bestand gekopieerd naar een andere schijf:** de serienummers kloppen niet. Bovendien klopt de handtekening dan niet meer, omdat de serienummers in het ondertekende ID-bestand staan. Er volgt een melding "onbekende schijf" en exitcode 6. Er wordt niets geschreven of verwijderd.
- **Schijf geformatteerd:** het ID-bestand is weg, dus de schijf is onbekend. Opnieuw `enroll` uitvoeren.
- **Gewone USB-stick zonder ID-bestand:** wordt stil genegeerd, zonder melding.

`disk-id.json` bevat geen geheimen. Wie de schijf heeft, kan het bestand lezen, maar zonder de registratie op de pc heeft hij daar niets aan.

## Controle, schijfstatus, rotatie en meldingen

Een back-up telt alleen als geslaagd als de zip volledig uitgepakt is en elke hash klopt. Pas daarna worden oude weekmappen verwijderd.

### Controle van de zip

1. Tijdens het schrijven wordt de SHA-256 per bestand berekend over precies de bytes die de zip ingaan (`io.MultiWriter`).
2. Daarna gaat de zip met `Sync()` naar de schijf en wordt hij gesloten.
3. De zip wordt opnieuw geopend met `archive/zip`. Elk bestand wordt volledig uitgepakt naar `io.Discard`; Go controleert daarbij de CRC-32. Daarna wordt de SHA-256 vergeleken met het manifest, en het aantal bestanden moet precies kloppen.
4. De hele zip wordt opnieuw gelezen voor `data.zip.sha256`.
5. Alleen als alles klopt, wordt `data.zip.part` hernoemd naar `data.zip`.

Uitpakken naar `io.Discard` bewijst dat de zip uitpakbaar is, zonder extra schijfruimte te gebruiken. Er is wel één beperking: Windows kan het teruglezen uit het cachegeheugen halen in plaats van van de schijf (zie open vragen).

### Schijfstatus

| Controle | Hoe | Bij een probleem |
| --- | --- | --- |
| Juiste schijf | Geregistreerde schijf (zie Schijfherkenning) die aan de beurt is | Waarschuwing, geen back-up |
| Bestandssysteem | `GetVolumeInformationW` | FAT32 en een zip van meer dan 4 GB verwacht: fout, advies om exFAT of NTFS te gebruiken |
| Vrije ruimte | `GetDiskFreeSpaceExW`; nodig = grootte van `C:\Data` + 5% + 100 MB, opgeteld over alle bronmappen | Fout, er wordt niets verwijderd |
| Schrijfbaar | Testbestand aanmaken en verwijderen | Fout |
| Gezondheid | `HealthStatus` van `MSFT_Disk` (zoals bij `Get-Disk`), via verborgen PowerShell of WMI | Warning: back-up gaat door, gele melding. Unhealthy: back-up gaat door, rode melding "vervang deze schijf". Onbekend: alleen vermelden |

Veel USB-sticks geven geen SMART-gegevens door. Daar is "Healthy" dus alleen wat Windows meldt, geen garantie.

### Rotatie

Na een geslaagde controle worden de back-upmappen gesorteerd op het moment van de back-up (altijd binnen hun eigen periode). De oudste worden verwijderd tot er 25 over zijn, en een lege jaarmap gaat ook weg. Alleen mappen die precies voldoen aan een patroon dat op deze schijf gebruikt is, worden aangeraakt; na een wijziging van `schedule` tellen de oude mappen gewoon mee. Een map die bij twee schema's kan horen of andere back-ups bevat, wordt nooit verwijderd, en een `folderPattern` dat zulke mappen zou opleveren wordt geweigerd. Elke schijf roteert apart: met twee schijven samen ongeveer 50 back-ups.

### Meldingen

De taak draait als de ingelogde gebruiker, zodat een `MessageBoxW` (bovenop, met focus) zichtbaar is. Daar is geen extra bibliotheek voor nodig.

| Situatie | Icoon | Inhoud |
| --- | --- | --- |
| Start | info, sluit vanzelf als het programma klaar is | "Back-up naar BACKUP1 bezig, schijf niet verwijderen" |
| Geslaagd | info | Schijf en letter, week, aantal bestanden, grootte bron en zip, "controle OK", gezondheid, vrije ruimte, aantal weekmappen, "je kunt de schijf verwijderen" |
| Geslaagd, bestanden overgeslagen | waarschuwing | Als hierboven, plus de eerste 10 vergrendelde bestanden |
| Verkeerde schijf | waarschuwing | "2026-W47 is voor BACKUP1, maar BACKUP2 is aangesloten" |
| Mislukt | fout | Reden, en "oude back-ups zijn niet verwijderd" |

## Kopie op een lokale locatie

Naast de USB-schijven kan er een kopie van alle back-ups in een lokale map staan: een tweede interne schijf, een vaste externe harde schijf, of een map die OneDrive (of iets vergelijkbaars) synchroniseert. De kopie is een extra plek, geen vervanging: er wordt alleen gekopieerd na een geslaagde back-up op een USB-schijf.

### Werking

- **Aan:** zodra `copyPath` is ingevuld. Leeg (standaard) is uit.
- **Alleen versleuteld:** de kopie bestaat alleen uit `.age`-bestanden. Is een back-up niet versleuteld (`encryption` `none`, of `auto` zonder `usb-backup.recipients`), dan wordt er niets gekopieerd, met een waarschuwing (exitcode 1). `config set copyPath` geeft dezelfde waarschuwing al bij opslaan. Zo komt een onversleutelde back-up nooit via een gesynchroniseerde map in de cloud.
- **Moment:** na de rotatie op de USB-schijf en vóór het rapport en het uitwerpen. De schijf wordt dus pas uitgeworpen als ook de kopie klaar is; het statusscherm toont "Kopie maken, schijf niet verwijderen" met voortgang.
- **Wat:** de periodemap die net gemaakt is, en daarna ook oudere periodemappen van deze schijf die nog niet in de kopie staan (aanvullen), nieuwste eerst, tot `copyKeep`. Een map wordt opnieuw gekopieerd als een `.sha256` op de schijf afwijkt van die in de kopie en de back-up op de schijf nieuwer is (bijvoorbeeld na opnieuw inpakken met een nieuwe sleutel). Alleen bestanden met een naam die bij een tag hoort (`<tag>.zip.age`, `.sha256`, `<tag>.index.age`) en `report.txt`; geen symlinks, geen `.part`.
- **Indeling:** dezelfde periodemappen als op de USB-schijf, plat onder `copyPath` (zonder `targetFolder` en zonder map per schijf), met een eigen `keys.json` waarin per map staat van welke schijf, met welke sleutels en wanneer de back-up is gemaakt. Er komt geen `disk-id.json` en geen `last-backup.txt`.
- **Veilig schrijven:** elk bestand gaat eerst naar `.part`, met `Sync`, wordt teruggelezen en vergeleken met de SHA-256 die tijdens het kopiëren is berekend, en voor `.zip.age` ook met het `.sha256`-bestand op de schijf (dat controleert meteen de USB-schijf). Pas dan volgt het hernoemen. OneDrive kan een bestand kort vergrendelen tijdens het uploaden; hernoemen en verwijderen worden daarom tot 5 keer opnieuw geprobeerd, met oplopende wachttijd tot 10 s. Een achtergebleven `.part` wordt bij de volgende kopie opgeruimd.
- **Ruimte:** vooraf wordt de vrije ruimte op de kopielocatie gecontroleerd (grootte van wat gekopieerd moet worden + 5% + 100 MB). Past niet alles, dan gaat de huidige map voor en worden oudere mappen die nog niet in de kopie staan overgeslagen (komen een volgende keer); past ook de huidige map niet, dan wordt er niets gekopieerd, met een waarschuwing. Er wordt nooit iets in de kopie verwijderd om ruimte te maken vóór een geslaagde kopie.
- **Mislukt:** de USB-back-up blijft geslaagd; de kopie geeft een waarschuwing (exitcode 1), een melding in het rapport en `--json` (`copy`: map, status, gekopieerde en verwijderde mappen, fout). Niet beschikbaar (externe schijf niet aangesloten, map weg) is ook een waarschuwing. Er wordt niets in een map gemaakt die niet bestaat behalve `copyPath` zelf, en alleen als de bovenliggende map bestaat.
- **Proefrun:** `run --dry-run` toont welke mappen naar de kopie zouden gaan en welke daar zouden worden verwijderd.

### Bewaren in de kopie

- `copyKeep` (standaard `50`) mappen, over alle schijven samen; `0` = nooit verwijderen. `copyKeepMinDays` (standaard `0`) beschermt jonge mappen, zoals `keepMinDays`.
- Dezelfde rotatiecode als op de USB-schijf, maar strenger: alleen mappen die in de `keys.json` van de kopie staan (dus door het programma zelf gekopieerd zijn) en precies aan een vastgelegd patroon voldoen. De map die net gekopieerd is, gaat nooit weg. Rotatie alleen na een geslaagde kopie van de huidige map.

### Veiligheid van de locatie

- `copyPath` staat in de ondertekende instellingen, dus alleen de operator kiest hem.
- Bij opslaan geweigerd: een relatief pad, een netwerkpad (`\\server\share`, `\\?\UNC\…`), een pad dat gelijk is aan een bronmap, erin ligt of er een bevat (anders neemt de volgende back-up de kopieën mee), de configuratie- of logmap.
- Bij elke kopie geweigerd (waarschuwing, niets geschreven): een `copyPath` op een aangesloten back-upschijf, en een bestaande map die niet leeg is en geen `keys.json` van een kopie heeft (een kopie start nooit in een map met andere bestanden).
- Op Windows moet de ingelogde gebruiker in de map mogen schrijven (de back-up draait zonder beheerdersrechten); de bestanden zijn versleuteld, dus andere lezers zien alleen versleutelde gegevens. Nieuwe bestanden krijgen op Linux 0600 en mappen 0700.
- OneDrive met "bestanden op aanvraag": een map die alleen online staat, wordt bij lezen eerst gedownload. Bladeren en herstellen vanaf de kopie kan dus langer duren; het herstelscherm meldt dat.

### Herstellen vanaf de kopie

`list`, `restore` en `verify` krijgen `--from-copy`: dan leest het programma de kopielocatie in plaats van de USB-schijven, met dezelfde sleutels en hetzelfde formaat. In het herstelscherm staat bovenaan een keuze *USB-schijf* of *Lokale kopie*. `status` toont ook de kopie: map, aantal back-ups, laatste kopie en vrije ruimte.

### Sleutelrotatie en de kopie

Na `keys rotate` staat ook `copy` in `pendingDisks` als `copyPath` is ingevuld. `keys rewrap --from-copy` pakt de bestanden in de kopie opnieuw in, op dezelfde veilige manier als op een schijf; het operatorscherm toont de kopie bij **Nu bijwerken**. Mappen die nog op een USB-schijf staan, worden daarnaast vanzelf opnieuw gekopieerd zodra die schijf is bijgewerkt (afwijkende `.sha256`).

## Installatie, configuratie en logging

Na de setup (zie Installatiepakketten) registreert het programma zelf de taak in Taakplanner; dat kan ook later vanuit het instellingenscherm of met usb-backup-cli install.

### Installatie

- **Dubbelklikken zonder argument:** de vraag "Automatische USB-back-up instellen?" verschijnt, met bron en schijfindeling erbij. Bij "Ja" wordt de taak geregistreerd.
- **Taak "USB Backup":**
  - Trigger: gebeurtenis 1006 in `Microsoft-Windows-Partition/Diagnostic`
  - Actie: `"<pad>\usb-backup.exe" run`
  - Draait als de huidige gebruiker, alleen als die is ingelogd (InteractiveToken, zodat meldingen zichtbaar zijn), zonder adminrechten (LeastPrivilege)
  - MultipleInstances = IgnoreNew; geen beperking op batterij; maximaal 12 uur
- **Registratie:** de XML-definitie wordt als UTF-16 LE met BOM naar een tijdelijk bestand geschreven en geregistreerd met `schtasks /Create /TN "USB Backup" /XML <bestand> /F`, in een verborgen venster.
- **Verwijderen:** `usb-backup.exe uninstall` verwijdert de taak. Het pad naar de exe staat in de taak, dus wie de exe verplaatst, moet opnieuw installeren.

### Configuratie

In de configuratiemap (Windows C:\\ProgramData\\USB Backup, Linux /etc/usb-backup of \~/.config/usb-backup) mag een `usb-backup.json` staan. Ontbreekt die, dan gelden de standaardwaarden.

Alle instellingen staan in het operatorscherm en zijn ook met `usb-backup-cli config set <sleutel> <waarde>` te wijzigen. Elke wijziging wordt gecontroleerd voordat hij wordt opgeslagen, en gelogd met oude en nieuwe waarde.

| Groep | Sleutel | Standaard | Betekenis |
| --- | --- | --- | --- |
| Bronnen | `sources` | `[{"tag":"Data","path":"C:\\Data"}]` | Bronmappen, elk met tag, pad en eigen `exclude` |
| Bronnen | `exclude` | `*.tmp`, `~$*`, `Thumbs.db`, `desktop.ini` | Uitsluitingen voor alle bronmappen |
| Bronnen | `followSymlinks` | `false` | Linux: symlinks volgen of als link opslaan |
| Doel | `targetFolder` | `Backup` | Map op de USB-schijf waarin alles komt, bijvoorbeeld `Back-ups\Kantoor` |
| Doel | `folderPattern` | `{year}\{week}` | Indeling van de mappen. Standaard bij `day`: `{year}\{month}-{day}`, `month`: `{year}-{month}`, `insert`: `{year}\{month}-{day}_{hour}{minute}`; zo lopen schema's niet door elkaar |
| Doel | `archiveName` | `{tag}.zip` | Bestandsnaam per bronmap |
| Schema | `schedule` | `isoWeek` | Hoe vaak: `isoWeek`, `day`, `month` of `insert` (elk insteken); een `folderPattern` dat niet past verandert mee |
| Schema | `rotation` | `inTurn` | Schijfwissel: `inTurn` (om de beurt) of `any`. Oude waarden `oddEven` en `roundRobin` worden `inTurn` |
| Schema | `minIntervalHours` | `20` | Binnen dezelfde map pas opnieuw na deze tijd |
| Schema | `duplicateGuardMinutes` | `10` | Een nieuwe trigger binnen deze tijd wordt genegeerd |
| Bewaren | `keepPerDisk` | `25` | Aantal mappen per schijf; `0` = nooit verwijderen |
| Bewaren | `keepMinDays` | `0` | Mappen jonger dan dit nooit verwijderen, ook als `keepPerDisk` is bereikt |
| Bewaren | `freeSpaceAction` | `stop` | Bij te weinig ruimte: `stop`, of `deleteOldest` (oudste map eerst weg, nooit onder `keepMinDays`) |
| Zip | `compressionLevel` | `6` | Deflate-niveau 1 tot 9; `0` = alles zonder compressie |
| Zip | `storeExtensions` | jpg, png, mp4, mov, zip, 7z, rar, docx, xlsx, pptx | Deze types gaan zonder compressie in de zip |
| Zip | `lockedFiles` | `skip` | Vergrendelde bestanden: `skip` met waarschuwing, of `fail` |
| Controle | `verifyAfterBackup` | `true` | Zip na schrijven terugcontroleren |
| Controle | `verifyPreviousOnInsert` | `false` | Bij inpluggen ook de vorige back-up op die schijf terugcontroleren (bitrot) |
| Controle | `minFreePercent` | `5` | Marge boven de geschatte grootte |
| Schijven | `disksFile` | `usb-backup.disks.json` | Geregistreerde schijven, met naam en rol (zie Schijfherkenning) |
| Schijven | `requireHardwareSerial` | `false` | Schijven zonder hardware-serienummer weigeren |
| Schijven | `waitSeconds` | `30` | Hoe lang er op een schijfletter of koppeling gewacht wordt |
| Schijven | `ejectAfter` | `true` | Schijf na een geslaagde back-up automatisch veilig verwijderen |
| Kopie | `copyPath` | leeg | Lokale map voor een kopie van alle back-ups (zie Kopie op een lokale locatie); leeg = uit |
| Kopie | `copyKeep` | `50` | Aantal mappen in de kopie, over alle schijven samen; `0` = nooit verwijderen |
| Kopie | `copyKeepMinDays` | `0` | Mappen in de kopie jonger dan dit nooit verwijderen |
| Versleuteling | `encryption` | `age` als er ontvangers zijn | `age` of `none` |
| Versleuteling | `recipientsFile` | `usb-backup.recipients` | Publieke sleutels, één per regel |
| Versleuteling | `vaultPath` | `%APPDATA%\USB Backup\herstel.vault` | Plek van de vault, ook op een sleutel-USB |
| Versleuteling | `operatorTimeoutMinutes` | `5` | Operatorscherm en wachtwoord vergeten na deze tijd |
| Meldingen | `notify` | `always` | `always`, `problemsOnly` of `never` |
| Meldingen | `language` | `nl` | Taal van scherm en meldingen: `nl` of `en` |
| Meldingen | `trayIcon` | `false` | Windows: sluiten verbergt het venster; het programma blijft als pictogram bij de klok en blijft op schijven letten (zie Systeemvak) |
| Updates | `updateCheck` | `true` | Automatisch, hoogstens één keer per 24 uur, bij de releasepagina kijken of er een nieuwe versie is (zie Automatische updates) |
| Updates | `updateRepo` | `https://github.com/macsnoeren/backup-usb` | De GitHub-repository waarvan de releases gevolgd worden; alleen `https://github.com/<eigenaar>/<repo>` |
| Logboek | `logPath` | configuratiemap | Map voor `usb-backup.log` |
| Logboek | `logMaxSizeMB` | `1` | Daarboven wordt het logboek omgewisseld |
| Logboek | `logKeep` | `5` | Aantal oude logbestanden |
| Logboek | `logLevel` | `info` | `error`, `warn`, `info` of `debug` |

Wijzigingen in `targetFolder` of `folderPattern` gelden voor nieuwe back-ups. Bestaande mappen blijven staan, en de rotatie herkent alleen mappen volgens het patroon dat in `Backup\keys.json` op de schijf is vastgelegd; zo verwijdert een gewijzigd patroon nooit per ongeluk andere mappen. `config export` en `config import` maken het mogelijk dezelfde instellingen op meerdere pc's te gebruiken (zonder sleutels of vault).

### Logging

- **`usb-backup.log`** staat in de configuratiemap; het instellingenscherm heeft een knop om het te openen: één regel per gebeurtenis, met tijdstempel. Boven 1 MB wordt het bestand hernoemd naar `usb-backup.log.1`.
- **`rapport.txt`** staat in elke weekmap, met de samenvatting van die back-up.

## Automatische updates

Het programma kijkt zelf of er een nieuwe versie is en biedt die aan; installeren blijft een keuze van de gebruiker. Dit is de enige plek waar het programma met een netwerk praat.

### Werking

- **Controle:** de CLI (`update check`) vraagt bij `https://api.github.com/repos/<eigenaar>/<repo>/releases/latest` de nieuwste volwaardige release op (prereleases en concepten zitten daar niet in). De repository komt uit `updateRepo`; alleen `https://github.com/<eigenaar>/<repo>` wordt geaccepteerd en de API-URL wordt daaruit afgeleid, zodat er nooit een vrije URL in de instellingen staat. Het verzoek bevat alleen `User-Agent: usb-backup/<versie>` en `Accept: application/vnd.github+json`: geen identificatie, instellingen of telemetrie.
- **Hoe vaak:** automatisch hoogstens één keer per 24 uur (`update check --auto`), alleen als `updateCheck` aan staat en het venster niet bezig is; met de hand altijd. De toestand (laatste controle, ETag, nieuwste versie, overgeslagen versie) staat in `usb-backup.update.json` in de logmap. Dat bestand is niet ondertekend en dus onbetrouwbaar: beschadigd wordt genegeerd.
- **Stil bij problemen:** offline, 403/429 (limiet van GitHub) of een vreemd antwoord geeft alleen een logregel, nooit een foutvenster.
- **Versies:** SemVer `vX.Y.Z[-pre]`. Een ontwikkelbuild (`dev`, `-dirty`, `e2e-test`) krijgt nooit een update aangeboden.
- **Echtheid:** eerst worden `SHA256SUMS` en `SHA256SUMS.ed25519` (klein) opgehaald en wordt de handtekening gecontroleerd tegen de ingebakken publieke sleutels; de handtekening noemt de versie, en die moet de versie van de release zijn waaronder de bestanden staan (de bestanden van een oude release onder een nieuwe tag worden geweigerd); pas daarna wordt de setup gedownload en wordt zijn SHA-256 vergeleken. Klopt iets niet, dan wordt er niets geïnstalleerd en toont het programma de releasepagina.
- **Downloaden (Windows amd64):** alleen `USB-Backup-Setup.exe`, naar `%LOCALAPPDATA%\USB Backup\updates\`, eerst als `.part` met een grens van 200 MiB en precies de opgegeven grootte, hash tijdens het schrijven, `Sync`, dan hernoemen. Annuleren of een fout laat niets achter. Windows arm64 en Linux krijgen alleen een melding met de link; daar installeert de pakketbeheerder of de gebruiker zelf.
- **Installeren (GUI):** de GUI opent het gecontroleerde bestand met `GENERIC_READ` en alleen `FILE_SHARE_READ`, hasht het op de open handle, vergelijkt met de hash uit het downloadverslag en start het dan met `ShellExecuteExW` zonder shell; de setup vraagt zelf om beheerdersrechten. Niet tijdens een back-up. Het venster sluit zichzelf netjes (ook het pictogram bij de klok) voordat de setup het zou stoppen. Na het installeren start het programma niet vanzelf opnieuw; de setup biedt dat aan.
- **Wat de gebruiker ziet:** een strook onderin het venster (onder de voettekst; het venster wordt er iets hoger van) met "Versie X is beschikbaar" en de knoppen Installeren (alleen als er een setup is), Later, Deze versie overslaan en Wat is er nieuw (opent de releasepagina, alleen `https://github.com/…`). Tijdens een back-up is de strook weg. Het venster vraagt de CLI 10 seconden na de start en daarna elke 6 uur (`update check --auto`, dus hooguit één netwerkverzoek per dag).
- **Rollen:** aan- of uitzetten en de repository kiezen is werk van de operator (ondertekende instellingen). Installeren mag elke gebruiker starten; Windows vraagt daarna om een beheerder.
- **Netwerkregels:** alleen `https`, alleen de hosts `github.com`, `api.github.com`, `objects.githubusercontent.com` en `release-assets.githubusercontent.com`, hoogstens drie omleidingen en alleen naar die hosts, time-out 15 s, antwoorden begrensd (1 MiB voor de releasegegevens, 64 KiB voor de sums). In een `fakes`-build wijst `USB_BACKUP_FAKE_UPDATE_API` naar een testserver; in productie bestaat die variabele niet.
- **Exitcodes:** geen nieuwe. Netwerkfouten vallen onder 11, een handtekening of hash die niet klopt onder 12, verkeerd gebruik onder 64.

## Grafische interface

Het programma krijgt een eigen venster met twee delen: een statusscherm dat gebruikers zonder uitleg kunnen volgen, en een instellingenscherm voor de beheerder. Het statusscherm opent bij dubbelklikken en kijkt meteen of de juiste schijf aanwezig is.

### Statusscherm (gebruiker)

Een groot icoon, één zin in grote letters en hooguit één knop. Het scherm volgt deze toestanden:

| Toestand | Wat de gebruiker ziet | Knop |
| --- | --- | --- |
| Geen schijf | "Plaats USB-schijf BACKUP1" (de schijf die aan de beurt is) | Geen; het scherm wacht en reageert vanzelf op inpluggen |
| Verkeerde schijf | "BACKUP1 is aan de beurt. Haal BACKUP2 eruit en plaats BACKUP1", of "De back-up van 2026-W47 is gemaakt op BACKUP1. Daarna: BACKUP2" | Geen |
| Onbekende schijf | "Deze schijf is niet geregistreerd" | Geen |
| Bezig | "Back-up bezig, schijf niet verwijderen", voortgang per bronmap ("Boekhouding, 2 van 3") met percentage en resterende tijd | Annuleren |
| Controleren | "Back-up wordt gecontroleerd", voortgangsbalk | Geen |
| Kopie maken | "Kopie maken, schijf niet verwijderen", voortgangsbalk (alleen met `copyPath`) | Annuleren (de back-up op de schijf blijft geslaagd) |
| Gelukt | Groen vinkje: "Alles is in orde. Je kunt de schijf verwijderen" | Schijf veilig verwijderen |
| Gelukt met waarschuwing | Oranje: "Back-up gemaakt, maar 3 bestanden waren in gebruik" | Details |
| Mislukt | Rood: "Back-up mislukt" en de reden in gewone taal | Opnieuw proberen |

Onder de hoofdzin staat altijd klein: laatste geslaagde back-up per schijf, gezondheid van de aangesloten schijf en vrije ruimte. Rechtsboven staan naast het tandwiel een knop **?** voor de handleiding (zie Handleiding). Wordt een back-up gestart door de USB-trigger, dan opent hetzelfde venster vanzelf. De losse MessageBox-meldingen vervallen.

### Systeemvak (Windows, optioneel)

Met `trayIcon` aan blijft `usb-backup.exe` na het sluiten van het venster draaien, als gewoon gebruikersproces zonder beheerdersrechten; er is geen service. Standaard uit: dan verandert er niets.

- **Sluiten** (kruisje) verbergt het venster, ook tijdens een back-up. Alleen als het pictogram er echt staat; anders sluit het programma zoals altijd. **Afsluiten** (menu of pictogram) stopt het programma, niet tijdens een back-up en niet zolang de instellingen open staan.
- **Pictogram:** klik opent het venster; het menu heeft *USB Backup openen* en *Afsluiten*; de tekst toont de toestand. Herstart Verkenner, dan komt het pictogram terug.
- **Insteken met verborgen venster:** een Windows-event is alleen een seintje om te kijken. Het programma vraagt `disks` en vergelijkt met de vorige keer; alleen een geregistreerde schijf die er nog niet was start een back-up. Een andere stick doet dus niets, ook niet als er al een geregistreerde schijf in zit. De run krijgt die schijf mee (`--target`) als hij aan de beurt is, zodat een andere aangesloten schijf niet wordt gebruikt. Een schijf die tijdens een back-up wordt ingestoken, volgt daarna; niet na annuleren, en na een fout of waarschuwing alleen als hij aan de beurt is. Loopt er een andere back-up, controle of herstel (exitcode 5), dan volgt elke minuut een nieuwe poging, zonder venster.
- **Venster naar voren:** bij een back-up (één keer, niet opnieuw als de gebruiker het verbergt), bij een geregistreerde schijf die niet aan de beurt is of net is gebruikt, en bij een fout of waarschuwing. Gelukt met verborgen venster: alleen een melding. Niet bij geen schijf, een onbekende schijf of een andere back-up die al loopt (exitcode 5, bijvoorbeeld van een tweede ingelogde gebruiker).
- **USB-taak:** `usb-backup.exe --auto` laat een verborgen venster alleen kijken en haalt het niet naar voren. Na *Afsluiten* start de taak het programma zoals altijd. Met `trayIcon` aan heeft de taak geen tijdslimiet (anders stopt Taakplanner het programma na 12 uur); het instellingenscherm vraagt of de taak opnieuw geregistreerd mag worden, met de naam van de gebruiker voor wie, op de commandline is dat nog een keer `install`.
- **Starten bij inloggen:** een apart vinkje, standaard uit. `install --trigger login` zet `usb-backup.exe --tray` onder `HKLM\Software\Microsoft\Windows\CurrentVersion\Run` (alle gebruikers, vraagt beheerdersrechten, en alleen voor een programma in Program Files, dat gebruikers niet kunnen vervangen); het verwijderprogramma haalt het weg. Het venster start verborgen. Zit er dan al een schijf in die aan de beurt is, dan start de back-up, behalve bij `schedule` `insert`: inloggen (en een klik op het pictogram) is geen insteken. Staat `trayIcon` uit, dan stopt `--tray` meteen.

### Instellingenscherm (beheerder)

Bereikbaar via een tandwiel rechtsboven, alleen voor de operator en beveiligd met het vault-wachtwoord: wie dat wachtwoord kent, is operator. Het operatorscherm sluit na 5 minuten zonder activiteit. Tabbladen:

- **Algemeen:** lijst met bronmappen, elk met een tag; toevoegen via een mapkiezer, tag aanpassen, verwijderen, en per map uitsluitingen (bijvoorbeeld \*.tmp). Verder hoe vaak een back-up wordt gemaakt, het aantal te bewaren back-ups en de wachttijden. Er is één knop **Opslaan**, voor de gekozen instelling in de lijst; de frequentie (keuzelijst) en de vinkjes gelden direct bij wijzigen, zoals ze er staan. De kopielocatie heeft een knop **Kopiemap kiezen…** met een mapkiezer, en **Kopie uit**
- **Schijven:** aangesloten en geregistreerde schijven naast elkaar; per schijf de laatste back-up en of hij aan de beurt is; knoppen Registreren (met naam) en Vergeten
- **Versleuteling:** aan of uit, sleutelpaar maken met een scherm dat dwingt de privésleutel op te slaan of te printen, ontvangers beheren
- **Starten bij insteken:** aan of uit, een vinkje onder Algemeen (dag- en weektaken zijn vervallen)
- **Controle en herstel:** back-ups controleren of terugzetten met de privésleutel, van een USB-schijf of uit de lokale kopie; logboek bekijken
- **Help:** opent de handleiding, net als de knop **?** in het statusscherm

Alles wat hier kan, kan ook met de CLI; het scherm roept dezelfde interne functies aan.

### Vormgeving (fase 17)

Het venster volgt Windows 11 zonder nieuwe bibliotheek of HTML-laag; alles blijft windigo en Win32.

- **Eén instellingenvenster:** navigatie links (Algemeen, Schijven, Sleutels, Bladeren en herstellen, Updates, Logboek en taal, Over en Help) en een pagina rechts. Alleen vragen die een antwoord nodig hebben (wachtwoord, mapkiezer, bevestiging, fout) zijn nog een modaal venster. De time-out van 5 minuten sluit het hele venster.
- **Thema:** licht of donker volgens Windows (`AppsUseLightTheme`), de accentkleur van Windows, donkere titelbalk en ronde hoeken via DWM (Windows 11; Windows 10 negeert die attributen). In hoog contrast tekent het programma niets zelf en gebruikt het alleen systeemkleuren en standaardknoppen. Een themawissel (`WM_SETTINGCHANGE`, `WM_THEMECHANGED`) tekent het venster opnieuw.
- **Typografie en afstand:** Segoe UI Variable, terugval Segoe UI; typeschaal kop 20 pt, tekst 10,5 pt, bijschrift 9 pt; raster 8 px, hoekstraal 8 px; alles geschaald naar de DPI van het systeem (en naar die van het scherm zodra per-monitor-DPI kan, zie Techniek).
- **Statuskaart:** per toestand een getekend pictogram (USB-stekker, vinkje, waarschuwing, kruis, klok, draaiende indicator), kop en toelichting ernaast en een accentbalk in de kleur van de toestand; een dunne voortgangsbalk in de accentkleur; onderaan per schijf een kaartje met laatste back-up, vrije ruimte met balkje en gezondheid, plus een kaartje voor de kopie. De tekstregel uit het model blijft bestaan voor het pictogram bij de klok.
- **Knoppen:** primaire knop in de accentkleur, secundaire knop omlijnd, met hover-, druk-, focus- en uitgeschakelde toestand; tandwiel en ? als pictogramknoppen. Enter en Escape werken als voorheen.
- **Meldingen:** korte bevestigingen ("Opgeslagen en ondertekend", "Geen update") verschijnen 4 seconden als strook onderin het venster; fouten en vragen blijven een dialoog. De updatestrook staat op dezelfde plek.
- **Formulieren:** Algemeen is een formulier per groep uit de instellingentabel (Bronnen, Schema, Bewaren, Schijven, Kopie, Meldingen) met passende controls; de ruwe sleutel/waarde-lijst blijft als Geavanceerd. Elke wijziging gaat nog steeds via `config set`; een validatiefout markeert het veld.
- **Bladeren en herstellen:** mappenboom links, bestandenlijst met vinkjes en een broodkruimelpad; een zoekveld filtert de geladen lijst. Elke knop van het pad is zo breed als zijn tekst; past het pad niet, dan vallen de middelste mappen weg achter "…". De lijst toont namen binnen de open map, een zoekresultaat het hele pad.
- **Eerste installatie:** dezelfde stappen als nu (wachtwoord, break-glass-sleutel, bronmap, schijf, klaar) als wizard met voortgang bovenaan en Terug/Volgende; de bevestiging van de break-glass-sleutel kan niet worden overgeslagen en Terug komt er niet voorbij.
- **Schaalbaar:** het venster is te vergroten en te maximaliseren, met een minimummaat. De lay-out is een pure functie van breedte, hoogte en DPI, zodat tests hem kunnen controleren.
- **Toegankelijk:** tabvolgorde, zichtbare focus, toetsenbord voor de navigatie en een toegankelijke naam (venstertekst) op elke eigen control.

Bewust niet: WebView2 of een andere HTML-laag, een eigen titelbalk, animaties behalve de draaiende indicator, een andere GUI-bibliotheek. Eigen controls tonen nooit een geheim; wachtwoordvelden blijven de standaardcontrol van Windows.

### Rollen

| Rol | Wie | Kan | Heeft nodig |
| --- | --- | --- | --- |
| Gebruiker | Iedereen achter de pc | Schijf insteken, status en voortgang zien, schijf veilig verwijderen | Niets |
| Operator | Beheerder | Instellingen, schijven registreren, sleutels beheren, bladeren, herstellen, rotatie bijwerken, logboek | Vault-wachtwoord |
| Noodherstel | Wie de break-glass-sleutel uit de kluis haalt | Herstellen, en een nieuwe vault aanmaken als het wachtwoord kwijt is | Break-glass-sleutel |

Voor back-ups is geen geheim nodig, omdat versleutelen alleen de publieke sleutels gebruikt. Daardoor werken automatische back-ups zonder dat er een wachtwoord op de pc staat. Op de commandline geldt hetzelfde: `run`, `status` en `disks` zonder wachtwoord; `list`, `restore`, `verify --full`, `keys` en `enroll` vragen het vault-wachtwoord.

### Techniek

- **Bibliotheek:** windigo, een Go-wrapper rond de Win32-API zonder cgo. Cross-compilen blijft daardoor één `go build`, en het venster ziet eruit als een gewoon Windows-programma. Fyne en Wails vallen af: Fyne vraagt cgo en OpenGL, Wails een webview en een zwaardere build.
- **Een instantie:** opent iemand het programma terwijl een back-up loopt, dan komt het bestaande venster naar voren.
- **Inpluggen detecteren:** het venster luistert naar `WM_DEVICECHANGE`, zodat het meteen reageert zonder steeds te zoeken. De schijvenlijst in de eerste installatie en in de instellingen ververst op dezelfde melding.
- **Achtergrond:** de back-up draait in een aparte goroutine, die voortgang naar het venster stuurt. Het venster blijft daardoor bruikbaar.
- **Manifest:** het icoonbestand (`.syso`) bevat ook het toepassingsmanifest: common controls 6.0 (themed controls), Windows 10 en 11 als ondersteunde versies en `longPathAware`. De CLI krijgt hetzelfde manifest. Het manifest zet geen DPI-bewustzijn: windigo zet bij de start zelf systeem-DPI-bewustzijn en stopt met een panic als die aanroep mislukt, wat Windows doet zodra het manifest het bewustzijn al heeft gezet. Per-monitor-DPI (`PerMonitorV2`) staat daarom onder "Open punten" in `docs/tasks.md`; tot die tijd schaalt Windows het venster op een tweede scherm zelf.
- **Tekenen:** eigen controls (statuskaart, knoppen, voortgangsbalk, kaartjes, navigatie) zijn child windows met dubbel gebufferde `WM_PAINT`; pictogrammen worden met de tekenprimitieven van het programma-icoon (`internal/draw`) op 4× getekend en verkleind. Kleuren, maten en lettertypen komen uit het pure pakket `internal/gui/theme`, dat op Linux te testen is.

## Bladeren en herstellen

In het venster kun je door alle back-ups op de aangesloten schijf bladeren en losse bestanden of mappen terugzetten. Omdat de back-ups versleuteld zijn, vraagt het herstelscherm eerst om de privésleutel; die wordt alleen in het geheugen gehouden en nooit opgeslagen.

### Zo werkt het voor de gebruiker

1. **De operator kiest Bestand terugzetten via het tandwiel; gewone gebruikers zien deze knop niet**.
2. Wachtwoord van de vault invullen. In nood kan in plaats daarvan de break-glass-sleutel gekozen, geplakt of als QR-code ingescand worden.
3. Links een lijst met weken ("week 47, 2026") en per week de bronmappen; rechts een mappenboom met naam, grootte en wijzigingsdatum, plus een zoekveld.
4. Kiezen hoeveel: **wat is aangevinkt**, **de geopende map met alles erin** of **de hele back-up van deze bron**. En waarheen: **Herstellen naar een map…** (altijd zelf gekozen, geen standaardmap; besluit van de eigenaar, 2026-12-28) of **Terugzetten op de oude plek** (bestaande bestanden worden nooit overschreven, de teruggezette krijgen een andere naam; bij een hele map vraagt het programma eerst of dat de bedoeling is).
5. Een venster toont de voortgang in bytes, met Annuleren. De sessie van de operator verloopt niet zolang het herstel loopt.
6. Na afloop: aantal teruggezette bestanden, wat is overgeslagen of een andere naam kreeg, en de vraag om de map te openen.

### Index per bronmap

Om te bladeren zonder een hele zip van gigabytes te ontsleutelen, schrijft de back-up per bronmap een kleine index: `<tag>.index.age`. Die bevat per bestand het pad, de grootte, de wijzigingsdatum, de SHA-256 en de positie in de zip. Ook de index is versleuteld met age, want bestandsnamen kunnen gevoelig zijn.

- **Bladeren:** alleen de index wordt ontsleuteld; dat duurt een seconde, ook bij grote back-ups. Een map toont de grootte en het aantal bestanden van alles erin.
- **Een bestand terugzetten:** de zip wordt als stroom ontsleuteld tot het gevraagde bestand en daar gestopt. Een bestand achteraan een grote zip kost dus even; de voortgangsbalk toont dat.
- **Controle:** elk teruggezet bestand wordt vergeleken met de SHA-256 uit de index. Een beschadigd bestand wordt niet bewaard en komt in de uitslag; de andere bestanden worden wel teruggezet en de exitcode is 12 of 13. Een volle of verdwenen schijf stopt het herstel wel.
- **Index kwijt of beschadigd:** dan valt het scherm terug op de zip zelf door alles te ontsleutelen, en meldt dat dit langer duurt.

Zonder versleuteling werkt alles hetzelfde, maar dan zonder sleutelvraag en met directe toegang tot de zip.

## Versleuteling

De zip wordt versleuteld met [age](https://age-encryption.org) en een publieke sleutel. Op de pc staat daardoor geen wachtwoord of geheime sleutel, en een verloren of gestolen USB-schijf is onleesbaar, ook de bestandsnamen.

### Afweging

| Optie | Geheim op de pc nodig | Bestandsnamen verborgen | Volledige uitpakcontrole automatisch | Terugzetten | Werk |
| --- | --- | --- | --- | --- | --- |
| **age, publieke sleutel (gekozen)** | Nee, alleen de publieke sleutel | Ja | Nee, alleen controle van het versleutelde bestand (zie hieronder) | Eigen `restore`-commando of de `age`-tool, met de privésleutel | Go-bibliotheek `filippo.io/age`, streaming |
| age met wachtwoord, opgeslagen met DPAPI | Ja, beveiligd met het Windows-account | Ja | Ja | Wachtwoord | Iets meer: DPAPI en het beheer van het wachtwoord |
| AES-256-zip (WinZip AE-2) | Ja, het wachtwoord | Nee, namen en groottes blijven zichtbaar | Ja | 7-Zip, met het wachtwoord | Externe zipbibliotheek; ZipCrypto moet vermeden worden |
| BitLocker To Go op de schijven | Nee, automatisch ontgrendelen op deze pc | Ja, de hele schijf | Ja, er verandert niets | Herstelsleutel op een andere pc | Geen code; aanzetten vraagt Windows Pro of hoger |

BitLocker To Go is een goede aanvulling, los van de app: daarmee is de hele schijf versleuteld, ook logboeken en mapnamen. In de app zelf kiezen we age, omdat het niet afhangt van de Windows-editie en er geen geheim op de pc hoeft te staan.

### Sleutelbeheer: operationeel en break-glass

Elke back-up heeft twee ontvangers: een operationele sleutel voor dagelijks herstel en een break-glass-sleutel voor noodgevallen. age werkt al met enveloppen: per bestand een willekeurige sleutel (de file key), die per ontvanger apart wordt ingepakt in de header. Een eigen AES-laag is daarom niet nodig; twee ontvangers geven precies dat model.

| Sleutel | Waar | Beveiliging | Gebruik |
| --- | --- | --- | --- |
| Operationeel | `herstel.vault` op de pc of een USB-sleutel | Privésleutel versleuteld met een wachtwoord (age scrypt) | Herstelscherm: wachtwoord invullen |
| Break-glass | Offline: geprint in een kluis, en eventueel een tweede USB-sleutel | Fysiek | Vault of wachtwoord kwijt, of de pc is weg |

- **Aanmaken:** in het instellingenscherm maakt **Sleutels instellen** beide post-quantum sleutelparen in één stap. De gebruiker kiest een wachtwoord voor de vault (minimaal 12 tekens, tweemaal invoeren). Daarna toont het programma de break-glass-sleutel één keer, met Printen (als tekst plus QR-codes) en Opslaan als. Het gaat pas verder als bevestigd is dat de sleutel bewaard is. Beide publieke sleutels gaan naar `usb-backup.recipients`.
- **Vault zonder de app:** `herstel.vault` is een gewoon age-bestand met wachtwoord. Met de losse tool werkt het ook: `age -d -i herstel.vault data.zip.age` vraagt om het wachtwoord.
- **Wachtwoord wijzigen:** alleen de vault wordt opnieuw versleuteld; de back-ups blijven gelijk.
- **Sleutel vervangen (bijvoorbeeld na een gelekt wachtwoord):** nieuw operationeel sleutelpaar, nieuwe ontvangerslijst. Nieuwe back-ups gebruiken de nieuwe sleutel; bestaande back-ups worden per schijf opnieuw ingepakt (zie Sleutelrotatie).
- **Controle:** `status` meldt het als er nog nooit met de break-glass-sleutel is getest; het herstelscherm heeft een knop **Break-glass testen**.

### Sleutelrotatie

Na `keys rotate` worden alle bestaande back-ups opnieuw ingepakt voor de nieuwe sleutel, schijf voor schijf zodra die wordt ingestoken. Zonder dat zou de oude sleutel tot 50 weken bruikbaar blijven (25 weken op elk van de twee schijven).

- **Opnieuw inpakken, niet opnieuw versleutelen:** een age-bestand begint met een kleine header met de bestandssleutel, ingepakt per ontvanger. Bij rotatie wordt die bestandssleutel met de oude sleutel uitgepakt, opnieuw ingepakt voor de nieuwe ontvangers (operationeel nieuw + break-glass), en de header-MAC opnieuw berekend. De versleutelde inhoud wordt ongewijzigd gekopieerd. Dat gaat zo snel als de schijf kan kopiëren, zonder ontsleutelen of opnieuw zippen.
- **Veilig vervangen:** het nieuwe bestand wordt eerst als `.part` geschreven, met de nieuwe sleutel gecontroleerd (header openen en de hash van de inhoud vergelijken), en pas dan over het oude heen hernoemd. Ook de index-bestanden worden zo omgezet.
- **Eigen code:** filippo.io/age heeft geen functie om alleen de header te vervangen. De header wordt daarom met eigen code gelezen en geschreven volgens de openbare age-specificatie, met tests tegen de bibliotheek.
- **Beperking:** de bestandssleutel blijft dezelfde. Had iemand met de oude sleutel al een kopie van een back-up, dan helpt rotatie voor die kopie niet. Wie dat geval wil afdekken, gebruikt `keys rotate --full`: alles wordt opnieuw versleuteld, wat zo lang duurt als een volledige back-up.

### Sleutelgeschiedenis in de vault

De vault bevat niet één sleutel maar een lijst:

| Veld | Voorbeeld | Betekenis |
| --- | --- | --- |
| `id` | `k2` | Korte naam |
| `fingerprint` | SHA-256 van de publieke sleutel, eerste 16 tekens | Om back-ups aan een sleutel te koppelen |
| `status` | `actief` of `uitgefaseerd` | Alleen de actieve sleutel wordt gebruikt voor nieuwe back-ups |
| `retired` | 2026-12-01 | Wanneer uitgefaseerd |
| `pendingDisks` | `["BACKUP2"]` | Schijven die nog oude back-ups hebben |

age-headers zeggen niet voor welke sleutel ze zijn ingepakt. Daarom schrijft elke back-up de fingerprint van de gebruikte sleutel in `rapport.txt` en in `Backup\keys.json` op de schijf. Een fingerprint van een publieke sleutel is geen geheim.

### Wat de gebruiker ziet

1. Er zit een schijf in met back-ups van een uitgefaseerde sleutel. De gebruiker ziet alleen: "Deze schijf moet door de beheerder worden bijgewerkt"; de back-up zelf gaat gewoon door. In het operatorscherm staat de schijf met de knop **Nu bijwerken**.
2. Bijwerken vraagt het vault-wachtwoord, want de oude privésleutel is nodig. Een automatische back-up loopt gewoon eerst door; het bijwerken blijft dan als melding staan.
3. Na afloop haalt het programma de schijf van `pendingDisks` af. Zijn alle geregistreerde schijven bijgewerkt, dan vraagt het: "De oude sleutel is nergens meer nodig. Definitief verwijderen?" Pas na bevestiging wordt hij uit de vault gewist.

Op de commandline: `usb-backup-cli keys rewrap --target E: --password-stdin` en `usb-backup-cli keys status`. Lukt het opnieuw inpakken niet, dan blijft het oude bestand staan en volgt exitcode 13.

### Werking

- **Sleutels:** `usb-backup-cli keys init` maakt een hybride post-quantum sleutelpaar (ML-KEM-768 + X25519, vereist filippo.io/age v1.3.0 of nieuwer). De publieke sleutel (`age1…`) komt in `usb-backup.recipients` in de configuratiemap. De privésleutels worden beheerd zoals beschreven bij Sleutelbeheer: de operationele in de met wachtwoord beveiligde vault, de break-glass offline. Dat zijn twee ontvangers; er mogen er meer zijn. Ze moeten dan allemaal post-quantum zijn: age weigert een mix met gewone sleutels. Een post-quantum publieke sleutel begint met age1pq1 en is ongeveer 2000 tekens lang, dus hij hoort in het bestand, niet op de commandline.
- **Schrijven:** de stappen zijn bestanden, dan zip, dan age, dan de schijf, in één stroom. Er komt dus nooit een onversleutelde zip op de USB-schijf. Het bestand heet `data.zip.age`.
- **Wat onversleuteld blijft:** alleen `data.zip.age.sha256` en een `rapport.txt` zonder bestandsnamen. `manifest.sha256` gaat alleen mee binnen de versleutelde zip, omdat het anders alle bestandsnamen verraadt.
- **Controle zonder privésleutel:** de zip wordt in het geheugen gecontroleerd voordat hij versleuteld wordt, op CRC en SHA-256 per bestand. Daarna wordt het `.age`-bestand van de schijf teruggelezen en vergeleken met de SHA-256 die tijdens het schrijven over de versleutelde bytes is berekend. Zo is aangetoond dat wat op de schijf staat precies is wat er geschreven is.
- **Volledige controle met privésleutel:** `usb-backup-cli verify --identity sleutel.txt --all` ontsleutelt en pakt alles uit, bijvoorbeeld eens per maand handmatig. age verifieert elk blok van 64 KiB, dus elke beschadiging valt op.
- **Terugzetten:** `usb-backup-cli restore --identity sleutel.txt --week 2026-47 --to D:\Herstel`. Zonder de app kan het ook: `age -d -i sleutel.txt data.zip.age > data.zip`.

### Omgang met de privésleutel

De privésleutel bestaat alleen ontsleuteld in het geheugen van het CLI-proces, zo kort mogelijk, en wordt daarna gewist. Hij komt nooit op schijf, op het scherm, in een log of in een foutmelding.

- **Nooit op schijf:** geen tijdelijke bestanden met de sleutel of met ontsleutelde index of zip; ontsleutelen gebeurt als stroom naar de bestemming. Het geheugen met de sleutel wordt vastgezet met `VirtualLock`, zodat het niet naar het wisselbestand gaat.
- **Nooit zichtbaar:** de sleutel wordt nergens getoond, ook niet in `--json` of in logboeken. Uitzondering: het eenmalige break-glass-scherm bij het aanmaken. Wachtwoordvelden in de GUI tonen bolletjes en blokkeren kopiëren.
- **Wissen:** wachtwoord en sleutel staan in `[]byte`, nooit in een Go-`string` (die is onveranderlijk en kan niet gewist worden). Na gebruik worden ze overschreven met nullen, en het ontsleutelde vault-bestand ook. Het herstelscherm vergeet het wachtwoord na het herstellen, of na 5 minuten zonder activiteit.
- **Crashdumps:** de CLI meldt zich af bij Windows Foutrapportage (`WerAddExcludedApplication`) en zet `SetErrorMode`, zodat een crash geen geheugendump met de sleutel achterlaat.
- **Eerlijke grens:** Go kan geheugen kopiëren (garbage collector, groeiende slices), en de age-bibliotheek houdt intern een eigen kopie van de sleutel bij. Volledig wissen is in Go dus niet te garanderen. Daarom draait de sleutel in het kortlevende CLI-proces: als dat stopt, geeft Windows al het geheugen vrij. Wie het nog strakker wil, kan dat proces na elke herstelactie laten stoppen; dat is de standaard.

### Instellingen en exitcodes

| Sleutel of vlag | Standaard | Betekenis |
| --- | --- | --- |
| `encryption` | `age` als `usb-backup.recipients` bestaat, anders `none` | Versleuteling aan of uit |
| `recipientsFile` | `usb-backup.recipients` | Publieke sleutels, één per regel |
| `--identity <pad>` | geen | Privésleutel voor `verify` en `restore`; nooit opgeslagen |

Nieuwe exitcode: **13** betekent dat ontsleutelen mislukt is (verkeerde sleutel of beschadigd bestand). Staat versleuteling aan maar ontbreekt het sleutelbestand, dan stopt de back-up met code 10 en schrijft hij niets onversleuteld weg.

De belangrijkste waarschuwing: **zonder vault-wachtwoord én zonder break-glass-sleutel is de back-up waardeloos.** `keys init` toont de break-glass-sleutel daarom één keer en gaat pas verder na bevestiging dat hij bewaard is. `status` meldt het als er nog nooit met de break-glass-sleutel is getest.

## Commandline

Er zijn twee exe's. `usb-backup-cli.exe` doet al het werk: back-up, controleren, bladeren, herstellen, schijven, sleutels, planning. `usb-backup.exe` is alleen de GUI en roept onder water de CLI aan. Alles wat in de GUI kan, kan dus per definitie ook op de commandline.

- **Koppeling:** de GUI start `usb-backup-cli.exe <commando> --json-stream` als kindproces zonder venster. De CLI schrijft voortgang en resultaat als JSON-regels naar stdout (`{"event":"progress","tag":"Data","pct":42}`); de GUI tekent die. Annuleren gaat via een signaal op stdin.
- **Wachtwoord:** de GUI geeft het vault-wachtwoord via een pipe op stdin door, nooit als argument of omgevingsvariabele. De privésleutel zelf verlaat het CLI-proces nooit; de GUI ziet hem niet.
- **Taakplanner en scripts:** roepen de CLI direct aan. Die is een gewoon console-programma, dus cmd en PowerShell wachten erop en lezen de exitcode.
- **Wachtwoord op de commandline:** via `--password-stdin`, of de CLI vraagt erom zonder het te tonen. Geen argument, geen omgevingsvariabele.
- **Voorbeelden:** `usb-backup-cli restore --tag Boekhouding --week 2026-47 --file "Facturen\2026" --to D:\Hersteld` en `usb-backup-cli list --tag Data --week 2026-47 --path Documenten`

Een USB-trigger met de GUI start `usb-backup.exe --auto`, dat het venster toont en de CLI aanstuurt. Een trigger zonder gebruiker (geplande taak) start de CLI direct.

### Commando's

| Commando | Doel | Belangrijkste vlaggen |
| --- | --- | --- |
| `run` | Back-up maken van alle bronmappen, met dezelfde stappen als bij het inpluggen | `--target E:`, `--any-disk`, `--tag <tag>`, `--force`, `--wait`, `--dry-run`, `--quiet-skip`, `--json` |
| `verify` | Bestaande back-ups opnieuw controleren; met sleutel volledig uitpakken | `--from-copy`, `--target E:`, `--week 2026-47`, `--tag <tag>`, `--all`, `--password-stdin` of `--identity <pad>`, `--json` |
| `list` | Bladeren: weken, bronmappen en bestanden in een back-up tonen (leest de index) | `--from-copy`, `--week 2026-47`, `--tag <tag>`, `--path <map>`, `--search <tekst>`, `--password-stdin` of `--identity <pad>`, `--json` |
| `restore` | Back-up ontsleutelen en uitpakken naar een map; ook losse bestanden of mappen | `--from-copy`, `--week 2026-47`, `--tag <tag>`, `--file <pad>`, `--to <map>`, `--original` (terug naar de oorspronkelijke plek), `--password-stdin` of `--identity <pad>` |
| `status` | Aangesloten back-upschijven tonen: naam, gezondheid, vrije ruimte, weekmappen, laatste back-up | `--json` |
| `enroll` | Schijf registreren: ID-bestand schrijven, serienummers vastleggen | `<schijf>`, `--name BACKUP1` |
| `disks` | Geregistreerde en aangesloten schijven naast elkaar tonen | `--json` |
| `forget` | Registratie van een schijf verwijderen | `<naam>` |
| `keys init` | Operationeel en break-glass sleutelpaar maken (post-quantum), vault met wachtwoord aanmaken | `--vault <pad>`, `--breakglass-out <pad>` |
| `keys passwd` | Wachtwoord van de vault wijzigen | `--vault <pad>` |
| `keys rotate` | Nieuw operationeel sleutelpaar; oude back-ups blijven met break-glass te openen | `--vault <pad>` |
| `config` | Bronmappen en instellingen beheren | `add-source --tag --path`, `remove-source`, `set <sleutel> <waarde>`, `import`, `export` |
| `install` | Back-up starten bij insteken van een geregistreerde schijf | `--check` toont of het aan staat |
| `update check` | Bij de releasepagina kijken of er een nieuwe versie is | `--auto` (alleen als `updateCheck` aan staat en de vorige controle ouder is dan 24 uur), `--json` |
| `update download` | Windows: de setup van de nieuwste versie ophalen en controleren (handtekening en SHA-256) | `--json`, `--json-stream` |
| `update verify` | Een gedownloade `SHA256SUMS` met zijn `.ed25519`-handtekening controleren | `<sums> <handtekening>` |
| `update skip` | Een versie overslaan: de GUI biedt hem niet meer aan | `<versie>` |
| `uninstall` | Taak verwijderen | `--trigger usb\|all` (`all` ook dag- en weektaken van oudere versies) |
| `version`, `help` | Versie en uitleg tonen |  |

Voor alle commando's gelden ook: `--config <pad>`, `--log <pad>`, `--ui` of `--no-ui`, en `--quiet`.

- **`--target E:`:** gebruikt deze schijf. Het label moet nog steeds BACKUP1 of BACKUP2 zijn.
- **`--any-disk`:** laat de beurt los; elke back-upschijf is dan goed.
- **`--from-copy`:** `list`, `restore`, `verify` en `keys rewrap` lezen de lokale kopie (`copyPath`) in plaats van de USB-schijven.
- **`--force`:** negeert de grens van 10 minuten.
- **`--wait <s>`:** hoe lang er op een schijfletter gewacht wordt. Standaard 0 bij de CLI-exe en 30 bij de trigger.
- **`--dry-run`:** toont schijf, doelmap, verwachte grootte en welke weekmappen de rotatie zou verwijderen, en schrijft niets.
- **`--quiet-skip`:** geen melding bij exitcode 2 tot en met 4 (geen schijf, verkeerde schijf, kort geleden al gedaan).
- **`--json`:** één JSON-object op stdout met dezelfde inhoud als `rapport.txt`, bijvoorbeeld voor monitoring.
- **Meldingen:** de CLI-exe toont standaard geen MessageBox (`--ui` zet ze aan); `usb-backup.exe` toont ze standaard wel.

### Exitcodes

| Code | Betekenis |
| --- | --- |
| 0 | Geslaagd |
| 1 | Geslaagd, met waarschuwingen (overgeslagen bestanden, gezondheid Warning) |
| 2 | Geen back-upschijf aangesloten |
| 3 | Verkeerde schijf: een andere is aan de beurt |
| 4 | Overgeslagen: binnen de ingestelde tijd al een back-up gemaakt |
| 5 | Er loopt al een back-up (andere instantie) |
| 6 | Onbekende schijf: ID-bestand, handtekening of serienummers kloppen niet |
| 7 | Instellingen of registratielijst gewijzigd zonder geldige handtekening van de operator |
| 10 | Schijfcontrole mislukt (ruimte, bestandssysteem, schrijfbaar, sleutelbestand ontbreekt) |
| 11 | Fout bij lezen of schrijven |
| 12 | Controle van de back-up mislukt |
| 13 | Ontsleutelen of opnieuw inpakken mislukt (verkeerde sleutel, verkeerd wachtwoord of beschadigd bestand) |
| 64 | Verkeerd gebruik (onbekend commando of onbekende vlag) |

Bij een geplande taak zijn de codes 2 tot en met 4 normaal (de schijf zit er gewoon niet in). Scripts kunnen ze daarom apart behandelen van echte fouten.

### Voorbeelden

Dag- en weektaken op tijd zijn vervallen (besluit van de eigenaar, 2026-11-24): een back-up start bij het insteken van een geregistreerde schijf, of met de hand.

```
usb-backup-cli status
usb-backup-cli run --dry-run
usb-backup-cli run --target E: --force --json > rapport.json
usb-backup-cli verify --all
usb-backup-cli install
```

## Linux

`usb-backup-cli` draait ook op Linux, met dezelfde commando's, hetzelfde formaat op de USB-schijf en dezelfde sleutels. Een schijf die op Linux is gevuld, is op Windows te herstellen en andersom. De GUI blijft alleen voor Windows.

### Gebruik

```
sudo usb-backup-cli enroll /dev/sdb1 --name BACKUP1
usb-backup-cli config add-source --tag Projecten --path /home/maurice/projecten
usb-backup-cli run --quiet-skip

# crontab: elk uur kijken of de juiste stick erin zit
0 * * * *  /usr/local/bin/usb-backup-cli run --quiet-skip
```

Zit de stick er niet in, dan stopt `run` met exitcode 2, zonder melding. De grens van 10 minuten en de weekmap zorgen dat een uurlijkse cron niet elk uur een nieuwe back-up maakt: binnen dezelfde week wordt de bestaande weekmap alleen bijgewerkt als de vorige back-up ouder is dan `minIntervalHours` (standaard 20).

### Direct bij inpluggen (optioneel)

In plaats van cron kan `usb-backup-cli install --trigger usb` op Linux een udev-regel en een systemd-service maken. udev herkent de geregistreerde schijf aan het filesystem-UUID en start `usb-backup@<uuid>.service`, die de back-up uitvoert. udev zelf mag geen lange taken draaien; daarom loopt het via systemd.

### Platformverschillen

| Onderdeel | Windows | Linux |
| --- | --- | --- |
| Schijven vinden | `GetVolumeInformationW`, schijfletters | `lsblk --json` en `/sys/block`, gekoppelde mappen uit `/proc/self/mountinfo` |
| Volume-ID | Volume-serienummer | Filesystem-UUID |
| Partitie-ID | Partitie-GUID of disk signature | `PARTUUID` |
| Hardware-serienummer | `IOCTL_STORAGE_QUERY_PROPERTY` | `ID_SERIAL` via udev (`/run/udev/data`) |
| Koppelen | Door Windows | Is de stick niet gekoppeld, dan via `udisksctl mount` (zonder root) of `mount` als root naar `/run/usb-backup/<uuid>`; na afloop weer ontkoppelen |
| Gezondheid | `MSFT_Disk` HealthStatus | `smartctl -H` als het geïnstalleerd is, anders onbekend |
| Eén tegelijk | Mutex `Global\UsbBackup` | `flock` op `/run/lock/usb-backup.lock` |
| Starten bij inpluggen | Taakplanner | udev + systemd |
| Configuratie | C:\\ProgramData\\USB Backup | `/etc/usb-backup/` als root, anders `~/.config/usb-backup/` |
| Sleutel in geheugen | `VirtualLock`, uitgesloten van Foutrapportage | `mlock`, `prctl(PR_SET_DUMPABLE, 0)` tegen coredumps |
| Bestandsrechten | Wijzigingsdatum | Ook eigenaar, groep en rechten in de zip; symlinks als link opgeslagen, niet gevolgd |

In de repo krijgt elk platformpakket een `_linux.go` naast `_windows.go`. De build krijgt er `GOOS=linux GOARCH=amd64` (en `arm64`, bijvoorbeeld voor een Raspberry Pi) bij, en de CI test ook op Linux met echte loop-devices als nep-USB.

## Installatiepakketten

Windows krijgt een `USB-Backup-Setup.exe` en Linux een `.deb`, een `.rpm` en een `.tar.gz`. Alle pakketten worden in de CI op Linux gebouwd, zonder Windows-machine.

### Windows

- **Gereedschap:** NSIS (`makensis` draait op Linux). Voor beheerde omgevingen (Intune, GPO) kan er later een MSI bij via `wixl` uit msitools.
- **Installeert:** beide exe's in `C:\Program Files\USB Backup\`, een snelkoppeling in het startmenu en optioneel op het bureaublad, `usb-backup-cli` in het PATH, en een vermelding in Apps en onderdelen.
- **Configuratie en logboek:** naar `C:\ProgramData\USB Backup\` in plaats van naast de exe, omdat Program Files niet schrijfbaar is voor gewone gebruikers. De vault blijft per gebruiker in `%APPDATA%\USB Backup\` of op een sleutel-USB.
- **Na installatie:** het instellingenscherm opent als wizard: bronmappen kiezen, schijven registreren, sleutels maken, USB-trigger aanzetten.
- **Stil installeren:** `USB-Backup-Setup.exe /S`, met daarna `usb-backup-cli config import instellingen.json` om een vooraf gemaakte configuratie uit te rollen (zonder sleutels).
- **Bijwerken:** een nieuwe setup over de oude heen; configuratie, registraties en vault blijven staan.
- **Verwijderen:** haalt de exe's en de taken in Taakplanner weg. Configuratie en vault blijven staan, tenzij je dat aanvinkt; de back-ups op de USB-schijven worden nooit aangeraakt.
- **Ondertekenen:** setup en exe's met een code-signing-certificaat via `osslsigncode` (ook op Linux), tegen SmartScreen-waarschuwingen. Zonder certificaat werkt het ook, maar met een waarschuwing bij de eerste start.
- **Handleiding:** `manual.html` komt naast de exe's en in het startmenu (zie Handleiding).

### Linux

- **Gereedschap:** nfpm (een Go-tool) maakt `.deb` en `.rpm` vanuit één beschrijving; daarnaast een `.tar.gz` met `install.sh` voor andere distributies.
- **Installeert:** `/usr/bin/usb-backup-cli`, `/etc/usb-backup/` voor de configuratie, de systemd-unit `usb-backup@.service`, een voorbeeld van de udev-regel, een man-page en de handleiding in `/usr/share/doc/usb-backup/manual.html`.
- **Niets automatisch aan:** na installatie draait er nog niets. Inschakelen gebeurt bewust met `usb-backup-cli install`, of met een eigen cronregel.
- **Afhankelijkheden:** geen verplichte; `udisks2` en `smartmontools` zijn aanbevolen.
- **Verwijderen:** `apt remove` of `dnf remove` haalt de udev-regel weg; met `purge` ook `/etc/usb-backup/`.

### Release

Bij een git-tag bouwt de CI alles in één keer (bijvoorbeeld met GoReleaser): de exe's voor Windows amd64 en arm64, de Linux-binaries voor amd64 en arm64, de setup, de pakketten, en een `SHA256SUMS` met handtekening. Alles komt als downloads bij de release op GitHub.

Naast de cosign-handtekening (`SHA256SUMS.sig`, sleutelloos) krijgt elke release een `SHA256SUMS.ed25519`: een Ed25519-handtekening met de releasesleutel van de eigenaar over de versie (de tag, door GoReleaser doorgegeven als `RELEASE_TAG`) en de inhoud van `SHA256SUMS`, gemaakt door `scripts/signrelease` met de seed uit het CI-secret `RELEASE_SIGNING_SEED`; het bestand begint met de regel `version vX.Y.Z`. Die handtekening kan het programma zelf controleren (zie Automatische updates); ontbreekt het secret, dan faalt de release bewust. De publieke sleutels staan in `internal/update/pubkeys.go`; bij rotatie komt de nieuwe sleutel erbij en gaat de oude pas weg als geen ondersteunde versie hem nog nodig heeft.

### Handleiding

- **Bron:** `docs/manual/manual.md` (Engels), met schermafbeeldingen in `docs/manual/img/`. Op GitHub is hij zo leesbaar.
- **HTML:** `scripts/genmanual` (Go, standaardbibliotheek) maakt er één `manual.html` van, met de afbeeldingen ingebed, zodat hij zonder internet werkt. Alleen het beperkte Markdown dat de handleiding gebruikt (koppen, alinea's, lijsten, tabellen, code, afbeeldingen, koppelingen); `make manual` maakt hem, een test controleert dat elke afbeelding bestaat en dat de HTML geen scripts bevat.
- **Schermafbeeldingen:** automatisch. Een testbuild van de GUI (build-tag `fakes`) met `USB_BACKUP_SCREENSHOTS=<map>` speelt met een nep-CLI elke toestand van het statusscherm en elk instellingenvenster af, legt het venster vast met `PrintWindow` en slaat het op als PNG. De CI maakt ze op `windows-latest` en levert ze als artefact; wie ze wil bijwerken, zet ze in `docs/manual/img/` en commit. In productie bestaat deze modus niet.
- **In het programma:** de knop **?** en *Help* openen `manual.html` naast de exe met de standaardbrowser (`ShellExecute`, zonder shell); ontbreekt hij, dan de handleiding op GitHub. `usb-backup-cli help` noemt waar hij staat.

## Foutafhandeling en randgevallen

De vaste regel: bij twijfel wordt niets verwijderd, en een mislukte back-up laat geen half bestand achter.

| Situatie | Gedrag |
| --- | --- |
| Gebeurtenis 1006 komt meerdere keren, of ook bij het uittrekken | IgnoreNew zolang het programma loopt, plus `laatste-backup.txt` (10 minuten). Geen back-upschijf gevonden: stil stoppen |
| Geplande taak en inpluggen tegelijk | Benoemde mutex `Global\UsbBackup`: de tweede instantie stopt met exitcode 5 |
| Geplande taak terwijl er geen schijf in zit | Exitcode 2, geen melding (`--quiet-skip`) |
| Schijfletter nog niet toegewezen | Tot 30 s elke seconde opnieuw zoeken (bij de CLI-exe standaard 0 s) |
| Meer schijven tegelijk aangesloten | Alleen de schijf die aan de beurt is wordt gebruikt, tenzij `--any-disk` of `--target` is opgegeven |
| Zelfde schijf twee keer in dezelfde periode | Nieuwe zip vervangt de oude, pas na een geslaagde controle |
| Bestand vergrendeld (bv. Outlook `.pst`) | Overslaan, opnemen in het rapport, gele melding, exitcode 1 |
| Leesfout midden in een bestand | Back-up mislukt, `.part` wordt verwijderd, exitcode 11 |
| Schijf eruit getrokken tijdens de back-up | Schrijffout, exitcode 11. Een achtergebleven `.part` wordt bij de volgende start opgeruimd |
| Controle mislukt | `.part` wordt verwijderd, geen rotatie, rode melding, exitcode 12 |
| `C:\Data` ontbreekt of is leeg | Ontbreekt: fout. Leeg: waarschuwing, geen zip |
| Week 53 | Geen bijzonderheid: de beurt volgt het gebruik, niet het weeknummer |
| Paden langer dan 260 tekens | Go regelt het `\\?\`-voorvoegsel zelf; staat in het testplan |
| Systeemklok staat verkeerd | De mapnaam volgt de klok; de beurt niet (volgnummer) |

## Repo, build en tests

### Repo-structuur

De indeling volgt de gangbare Go-conventie: `cmd/` voor de programma's, `internal/` voor alle code die niet van buitenaf gebruikt mag worden, tests naast de code. Er is geen `pkg/`, omdat niets als bibliotheek bedoeld is.

```
usb-backup/
├─ cmd/
│  ├─ usb-backup-cli/        main.go: alleen argumenten doorgeven aan internal/cli
│  └─ usb-backup/            main.go: alleen de GUI starten (internal/gui)
├─ internal/
│  ├─ cli/                   commando's, vlaggen, exitcodes, --json, --json-stream
│  ├─ app/                   de stappen van run, verify, list, restore (zonder I/O-details)
│  ├─ archive/               zip, manifest, index
│  ├─ verify/                terugcontrole van zips
│  ├─ crypt/                 age-versleuteling, header rewrap
│  ├─ vault/                 vault met sleutelgeschiedenis
│  ├─ sign/                  Ed25519 voor config, registraties, ID-bestanden
│  ├─ secmem/                buffers wissen, lock, crashdumps uit
│  ├─ disk/                  registratie en herkenning
│  ├─ volume/                interface + volume_windows.go, volume_linux.go, fake.go
│  ├─ lock/                  lock_windows.go, lock_linux.go
│  ├─ task/                  Taakplanner, systemd, udev
│  ├─ rotate/                bewaarbeleid
│  ├─ week/                  periodes en schijfkeuze
│  ├─ config/                instellingen, validatie, paden per platform
│  ├─ logx/                  logboek
│  ├─ gui/                   windigo-vensters (alleen windows, build-tag)
│  └─ testutil/              nep-schijven, nep-klok, nep-CLI, golden files
├─ test/
│  └─ e2e/                   bouwt de echte binary en draait hem tegen nep-schijven
├─ testdata/                  vaste zips, configs, age-bestanden voor tests
├─ packaging/
│  ├─ windows/               NSIS-script, icoon, versieinfo
│  └─ linux/                 nfpm.yaml, systemd-units, udev-regel, man-page, install.sh
├─ scripts/                   hulpscripts voor handmatige tests (loop-device maken, enz.)
├─ docs/                      DESIGN.md, tasks.md, schermafbeeldingen
├─ .github/workflows/         ci.yml, release.yml
├─ .golangci.yml
├─ .goreleaser.yaml
├─ Makefile
├─ go.mod, go.sum
└─ README.md
```

- **`cmd/` blijft dun:** alleen `os.Exit(cli.Run(os.Args, os.Stdin, os.Stdout, os.Stderr))`. Daardoor is de hele CLI in tests aan te roepen zonder een proces te starten.
- **Afhankelijkheden van buiten zijn interfaces:** klok, schijven (`volume.Finder`), wachtwoordinvoer en taakregistratie. Productie gebruikt de echte, tests de nep-versie uit `testutil`.
- **Afhankelijkheden:** zo min mogelijk: `filippo.io/age`, windigo voor de GUI, en voor de rest de standaardbibliotheek.

### Build

```
VERSION=$(git describe --tags)

# CLI: console-programma, doet al het werk
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags "-s -w -X main.version=$VERSION" \
  -o dist/usb-backup-cli.exe ./cmd/usb-backup-cli

# GUI: geen consolevenster, start de CLI als kindproces
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags "-H windowsgui -s -w -X main.version=$VERSION" \
  -o dist/usb-backup.exe ./cmd/usb-backup
```

Beide exe's staan altijd samen in dezelfde map; de GUI controleert bij het starten of de CLI dezelfde versie heeft.

Voor ARM-laptops wordt `GOARCH=arm64` gebruikt. Een icoon en versie-informatie kunnen later met een `.syso`-bestand (bijvoorbeeld via goversioninfo). Een niet-ondertekende exe geeft bij de eerste start een SmartScreen-waarschuwing.

### Testplan

Alle tests draaien met gewoon `go test` op de eigen machine, zonder Docker of virtuele machines. Schijven, klok en wachtwoorden zijn in tests nep, zodat bijna alles op Linux én Windows te testen is.

| Laag | Waar | Draaien | Wat |
| --- | --- | --- | --- |
| Unit | `*_test.go` naast de code | `make test` (`go test ./...`) | Pure logica: week, rotatie, zip, hashes, config, handtekeningen. Tabeltests, `t.TempDir()` |
| Integratie | `*_integration_test.go`, build-tag `integration` | `make test-integration` | Een hele `run`, `restore` of `keys rewrap` via `cli.Run` tegen nep-schijven (mappen in `t.TempDir()`) en een nep-klok |
| End-to-end | `test/e2e/` | `make test-e2e` | Bouwt de echte binary, draait hem als proces, controleert uitvoer, exitcodes en bestanden op de nep-schijf |
| Lang | build-tag `long` | `make test-long` | Zip64 boven 4 GB, grote aantallen bestanden |
| Handmatig | `scripts/` + checklist in `docs/` | zelf | Echte USB-schijven, Taakplanner, udev, GUI, installers |

- **Nep-schijven:** `testutil.FakeDisks(t, "BACKUP1", "BACKUP2")` maakt mappen met eigen volume-serienummer, partitie-ID, vrije ruimte en gezondheid. De echte binary gebruikt ze via `USB_BACKUP_FAKE_DISKS`, alleen in een testbuild (build-tag `fakes`), zodat het in productie niet kan.
- **Nep-klok:** `USB_BACKUP_FAKE_NOW` in testbuilds, om week 53, jaargrenzen en `minIntervalHours` te testen.
- **Golden files:** verwachte uitvoer (rapport, JSON, taak-XML, systemd-units) in `testdata/`; bijwerken met `go test ./... -update`.
- **Snelle sleutels:** tests gebruiken vaste testsleutels uit `testdata/` en een lage scrypt-instelling, zodat de testset binnen een minuut klaar is.
- **Dekking:** `make cover` toont de dekking; doel 80% voor `internal/` exclusief `gui` en de platform-API-code.
- **CI:** dezelfde Make-doelen op ubuntu-latest en windows-latest. Linux-specifieke tests met een echt loop-device draaien alleen in CI (met sudo) en worden lokaal overgeslagen als er geen rechten zijn.

* **Unit (alle platforms):**
  - Om de beurt met 1 tot 5 schijven, elk schema, overgeslagen periodes; mappen inclusief 2026-W53 en 2027-W01
  - Zip en controle heen en terug: meerdere bronmappen, geneste en lege mappen, Unicode-namen, bestanden van 0 bytes; zip64 boven 4 GB in een nachtelijke run
  - Controle vangt één gewijzigde byte en een ontbrekende entry
  - age: versleutelen en ontsleutelen met operationele en break-glass-sleutel; mix van sleuteltypes geweigerd
  - Rewrap: header opnieuw inpakken, controleren tegen filippo.io/age, oude sleutel werkt daarna niet meer
  - Vault: verkeerd wachtwoord, sleutelgeschiedenis, buffers na gebruik nul
  - Ondertekening: gewijzigde config, registratielijst of ID-bestand wordt geweigerd (exitcode 7 of 6)
  - Rotatie: 27 mappen worden 25, over een jaargrens heen, met afwijkend patroon blijven andere mappen staan
  - Index en herstel: los bestand terugzetten, hash klopt, terugvallen zonder index
* **Integratie:** volledige run met twee nep-schijven (mappen op Windows, loop-devices op Linux), verkeerde schijf, gekopieerd ID-bestand, te weinig ruimte, onderbroken schrijven, sleutelrotatie over twee schijven
* **GUI:** toestanden van het statusscherm met een nep-CLI die JSON-regels afspeelt; operatorscherm sluit na de time-out
* **CI:** `go test ./...` op ubuntu-latest en windows-latest; bij een tag bouwt GoReleaser exe's, setup en pakketten
* **Handmatig:** echte schijven in- en uitpluggen, dubbele triggers, vergrendeld `.pst`, schijf eruit tijdens back-up, setup installeren, bijwerken en verwijderen, Linux met cron en met udev, slaapstand tijdens herstel

### Open vragen

- [ ] Moet BitLocker To Go op beide schijven er ook bij, als tweede laag naast age?
- [ ] Vergrendelde bestanden toch meenemen via een VSS-snapshot (Windows) of LVM/btrfs-snapshot (Linux)? Dat vraagt adminrechten.
- [ ] Het teruglezen na het schrijven buiten de cache om doen (`FILE_FLAG_NO_BUFFERING`, `O_DIRECT`)?
- [ ] Mag de vault ook op een aparte sleutel-USB staan in plaats van op de pc?
- [ ] Code-signing-certificaat aanschaffen voor de Windows-setup, of de SmartScreen-waarschuwing accepteren? SignPath Foundation is geprobeerd, maar gaf geen account (28-11-2026); dat pad is vervallen.
- [ ] Overstappen op ML-DSA voor de ondertekening zodra dat in de Go-standaardbibliotheek zit?
