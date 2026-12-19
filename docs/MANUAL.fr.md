[English](MANUAL.md) | [中文](MANUAL.zh.md) | [हिन्दी](MANUAL.hi.md) | [Español](MANUAL.es.md) | [العربية](MANUAL.ar.md) | **Français** | [বাংলা](MANUAL.bn.md) | [Português](MANUAL.pt.md) | [Bahasa Indonesia](MANUAL.id.md) | [اردو](MANUAL.ur.md) | [Русский](MANUAL.ru.md) | [Deutsch](MANUAL.de.md) | [日本語](MANUAL.ja.md) | [Tiếng Việt](MANUAL.vi.md) | [한국어](MANUAL.ko.md) | [繁體中文](MANUAL.zh-tw.md)

# traffic66 — collecteur et analyseur de trafic NetFlow, sFlow et IPFIX

Analyse de flux sFlow, NetFlow et IPFIX en un seul programme : qui consomme
la bande passante, où va le trafic et si les chiffres concordent avec les
compteurs d'interface des équipements eux-mêmes, dans une interface web et
dans une interface terminal.

Une alternative auto-hébergée à ntopng, ElastiFlow, pmacct avec Grafana ou
aux modules de flux de PRTG et SolarWinds NTA, pour la supervision réseau
(network monitoring), la surveillance de la bande passante
(bandwidth monitoring), les plus gros consommateurs (top talkers), la
détection de DDoS et de scans et l'analyse de pcap, sans Elasticsearch,
Kafka ni base de données séparée.

- Un seul exécutable pour Windows, Linux et macOS ; pas de base de données à installer, fonctionne hors ligne.
- Vos données de trafic restent sur votre propre serveur : aucune télémétrie, rien n’est envoyé à nous ni à un cloud. traffic66 ne se connecte qu’aux destinations que vous configurez (votre résolveur DNS, SNMP vers vos équipements, votre serveur syslog ou LDAP) ou lorsque vous demandez la mise à jour de la base géographique.
- sFlow v5, NetFlow v5/v9 et IPFIX sur n'importe quel port UDP, ou capture locale sur une interface.
- Vérifie ses chiffres par rapport aux compteurs d'interface (sFlow ou SNMP) et explique pourquoi ils diffèrent.
- Repère les scans, les essais de mots de passe, les mouvements latéraux, les envois inhabituels, les inondations et le trafic des listes de menaces, y compris à travers l'échantillonnage.
- `traffic66 capture.pcap` analyse des captures de paquets sans rien configurer.
- 16 langues. Gratuit pour un usage non commercial ; une entreprise peut l'évaluer moins de 32 jours, puis il lui faut une licence commerciale ([licence](#licence)).

![Vue d'ensemble : détections ouvertes, bande passante par application comparée à la même heure hier, principaux clients et services](images/overview.png)

<sub>Toutes les captures d'écran proviennent de `traffic66 demo`, un réseau d'entreprise simulé.</sub>

<a id="contents"></a>

## Sommaire

1. [Démarrage rapide](#1-quick-start)
2. [Exemples](#2-examples)
3. [Utilisateurs et mots de passe](#3-users-and-passwords)
4. [Envoyer les flux depuis vos équipements](#4-send-flows-from-your-devices)
5. [Vérifier que les flux arrivent](#5-check-that-flows-arrive)
6. [Interfaces et compteurs](#6-interfaces-and-counters)
7. [Noms, pays et listes de menaces](#7-names-countries-and-threat-lists)
8. [Utiliser l'interface web](#8-using-the-web-ui)
9. [Analyse hors ligne de pcap, interface terminal, capture locale](#9-offline-pcap-terminal-ui-local-capture)
10. [Options et données](#10-options-and-data)
11. [Sécurité et dépannage](#11-security-troubleshooting)
12. [Installation, mise à jour, proxy inverse, supervision](#12-install-upgrade-reverse-proxy-monitoring)

<a id="1-quick-start"></a>

<a id="1-try-the-demo"></a>

## 1. Démarrage rapide

1. Téléchargez l'archive de votre système : [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. Décompressez-la et lancez le programme :

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows : décompressez `traffic66-windows-amd64.zip` et lancez `traffic66.exe`. Lancé par double-clic, il tourne derrière une icône de la zone de notification : le navigateur s'ouvre sur l'interface web, le journal va dans `traffic66.log` dans le répertoire de données, et **Quitter** dans le menu de l'icône l'arrête proprement. Lancé depuis un terminal, il tourne dans ce terminal et Ctrl+C l'arrête.

macOS : lancez d'abord `xattr -dr com.apple.quarantine .` dans le dossier.

Ensuite :

- Interface web : `http://<IP du serveur>:8066`. Elle écoute sur toutes les interfaces réseau.
- Connexion : utilisateur `admin`, mot de passe `traffic66`. La première connexion impose un nouveau mot de passe.
- Faites envoyer vos équipements vers l'IP du serveur : sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739 (toutes les interfaces ; chaque port accepte tous les protocoles).
- **Linux, facultatif :** aucune modification du système n'est nécessaire pour démarrer. Si `netstat -su` montre plus tard des erreurs de tampon de réception qui augmentent sous charge, augmenter `net.core.rmem_max` peut aider ; la commande figure dans l'exemple de service Linux ci-dessous.

<a id="2-examples"></a>

<a id="2-install"></a>

## 2. Exemples

<a id="command-cheat-sheet"></a>

### Aide-mémoire des commandes

| Tâche | Commande |
|---|---|
| Collecter sFlow 6343, NetFlow v5/v9 2055, IPFIX 4739 (par défaut) | `./traffic66` |
| sFlow seul, UDP 6343 | `./traffic66 -listen sflow=:6343` |
| NetFlow v5/v9 sur 2055 et IPFIX sur 4739 seulement | `./traffic66 -listen netflow=:2055,ipfix=:4739` |
| Autres ports UDP | `./traffic66 -listen netflow=:9995,sflow=:6344` |
| Collecteurs sur une seule adresse IP | `./traffic66 -listen sflow=10.0.0.5:6343,netflow=10.0.0.5:2055,ipfix=10.0.0.5:4739` |
| Interface web sur une IP et un port | `./traffic66 -addr 10.0.0.5:8080` |
| Interface web sur cette machine seulement | `./traffic66 -addr 127.0.0.1:8066` |
| Interface web en HTTPS | activé par défaut sur une installation neuve ; `./traffic66 -tls` le force |
| Interface web en HTTP simple | `./traffic66 -http` |
| Répertoire de données | `./traffic66 -data /var/lib/traffic66` |
| Garder 7 jours de détail | `./traffic66 -retention-days 7` |
| Mémoire : 20 % de la RAM pour la base | `./traffic66 -memory 0.20` |
| Lister les cartes réseau pour la capture locale | `./traffic66 interfaces` |
| Capturer la carte réseau locale (Linux) | `sudo ./traffic66 -capture eth0 -listen ""` |
| Capturer la carte réseau locale (macOS) | `sudo ./traffic66 -capture en0 -listen ""` |
| Capturer la carte réseau locale (Windows, Npcap requis) | `.\traffic66.exe -capture Wi-Fi -listen ""` |
| Définir ou réinitialiser le mot de passe admin (ajouter -data DIR si utilisé) | `./traffic66 passwd` |
| Mot de passe admin aléatoire, affiché | `./traffic66 passwd -generate` |
| Ajouter un utilisateur ou changer son mot de passe | `./traffic66 passwd -user alice` |
| Lister les utilisateurs | `./traffic66 passwd -list` |
| Mot de passe pour ce lancement seulement (scripts, conteneurs) | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66` |
| Interface terminal sur la machine traffic66 | `./traffic66 tui` |
| Interface terminal vers un serveur distant | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66 tui -server http://192.0.2.50:8066 -user admin` |
| Langue de l'interface terminal | `./traffic66 tui -lang ja` |
| Analyser un fichier de capture | `./traffic66 capture.pcap` |
| Envoyer des flux de test à un collecteur | `./traffic66 simulate -to 192.0.2.50` |
| Démo avec équipements simulés | `./traffic66 demo` |
| Toutes les options | `./traffic66 serve -h` |

Langue de l'interface web : en bas du menu (pas d'option). Le reste : `traffic66 serve -h`.

<a id="device-configuration"></a>

### Configuration des équipements

`192.0.2.50` est traffic66, `192.0.2.1` l'équipement ; délais et taux d'échantillonnage : [section 4](#4-send-flows-from-your-devices).

```
! Cisco IOS-XE, NetFlow v9 (IPFIX: add "export-protocol ipfix" and use "transport udp 4739")
flow exporter T66
 destination 192.0.2.50
 transport udp 2055
 option sampler-table
flow monitor T66
 exporter T66
 record netflow ipv4 original-input
 cache timeout active 60
interface GigabitEthernet0/0/0
 ip flow monitor T66 input
```

```
# Huawei CloudEngine, sFlow
sflow agent ip 192.0.2.1
sflow collector 1 ip 192.0.2.50
interface 10GE1/0/1
 sflow sampling collector 1
 sflow sampling rate 4096
 sflow sampling inbound
 sflow counter collector 1
 sflow counter interval 30
```

```
# Huawei AR/NE, NetStream (NetFlow v9)
ip netstream export version 9
ip netstream export host 192.0.2.50 2055
ip netstream timeout active 1
interface GigabitEthernet0/0/1
 ip netstream inbound
 ip netstream sampler fix-packets 1000 inbound
```

```
# H3C Comware 7, sFlow
sflow agent ip 192.0.2.1
sflow collector 1 ip 192.0.2.50
interface Ten-GigabitEthernet1/0/1
 sflow sampling-rate 4096
 sflow flow collector 1
 sflow counter interval 30
 sflow counter collector 1
```

```
# Juniper EX/QFX, sFlow
set protocols sflow collector 192.0.2.50 udp-port 6343
set protocols sflow sample-rate ingress 4096
set protocols sflow interfaces ge-0/0/0

# Arista EOS, sFlow
sflow sample 4096
sflow destination 192.0.2.50
sflow run
```

```
# MikroTik RouterOS 7, NetFlow v9 (IPFIX: version=ipfix port=4739)
/ip traffic-flow set enabled=yes interfaces=all active-flow-timeout=1m
/ip traffic-flow target add dst-address=192.0.2.50 port=2055 version=9

# Linux host, softflowd
softflowd -i eth0 -n 192.0.2.50:2055 -v 9 -t maxlife=60
```

### Ouvrir le pare-feu

```
sudo firewall-cmd --permanent --add-port={6343,2055,4739}/udp --add-port=8066/tcp && sudo firewall-cmd --reload   # RHEL, Fedora
sudo ufw allow proto udp to any port 6343,2055,4739 && sudo ufw allow 8066/tcp                          # Ubuntu, Debian
New-NetFirewallRule -DisplayName traffic66 -Direction Inbound -Protocol UDP -LocalPort 6343,2055,4739 -Action Allow   # Windows
New-NetFirewallRule -DisplayName traffic66-web -Direction Inbound -Protocol TCP -LocalPort 8066 -Action Allow
```

N'autorisez les ports du collecteur que depuis les équipements qui exportent vers ce serveur.

Le collecteur conserve une quantité d'état bornée. Pour l'ensemble des exportateurs NetFlow et IPFIX, il garde au plus 100 000 modèles, 1 048 576 champs de modèle et 32 Mo de jeux de données en attente de leur modèle, et au plus 250 000 enregistrements en attente d'un taux d'échantillonnage ; une session d'exportateur garde au plus 512 modèles, et une adresse source peut ouvrir au plus 256 domaines d'observation. La table accepte 10 000 exportateurs (agents sFlow : 10 000, dont au plus 1 024 depuis une même adresse source). Lorsqu'elle est pleine, un exportateur qui n'a livré aucun enregistrement cède sa place à un nouveau, tout comme un exportateur resté silencieux plus de 10 minutes. Les exportateurs qui livrent des enregistrements gardent leur place.

### Interface web sur cette machine seulement, via SSH

```
./traffic66 -addr 127.0.0.1:8066                 # on the server
ssh -L 8066:127.0.0.1:8066 user@192.0.2.50        # on your PC, then open http://127.0.0.1:8066
```

### En service : Linux (systemd)

```
sudo mkdir -p /opt/traffic66 && curl -fsSL https://github.com/githubflyideas/traffic66/releases/latest/download/traffic66-linux-amd64.tar.gz | sudo tar xz -C /opt/traffic66 --strip-components=1
sudo useradd --system --no-create-home --shell /usr/sbin/nologin traffic66
sudo install -d -o traffic66 -g traffic66 /var/lib/traffic66
sudo -u traffic66 /opt/traffic66/traffic66 passwd -data /var/lib/traffic66
```

`/etc/systemd/system/traffic66.service`:

```
[Unit]
Description=traffic66 flow analytics
After=network-online.target

[Service]
User=traffic66
ExecStart=/opt/traffic66/traffic66 -data /var/lib/traffic66
Restart=on-failure
MemoryMax=2G
#AmbientCapabilities=CAP_NET_RAW CAP_NET_ADMIN   # only for local capture

[Install]
WantedBy=multi-user.target
```

La suggestion sur le tampon de réception du [Démarrage rapide](#1-quick-start) vaut ici aussi — sans elle, le noyau peut perdre des datagrammes de flux sous charge :

```
echo 'net.core.rmem_max=16777216' | sudo tee /etc/sysctl.d/90-traffic66.conf && sudo sysctl --system
sysctl net.core.rmem_max   # should print 16777216
sudo systemctl daemon-reload && sudo systemctl enable --now traffic66
journalctl -u traffic66 -f
```

### En service : Windows

```
New-Service -Name traffic66 -DisplayName traffic66 -StartupType Automatic `
  -BinaryPathName '"C:\traffic66\traffic66.exe" -data C:\traffic66\traffic66-data'
sc.exe failure traffic66 reset= 86400 actions= restart/60000/restart/60000/restart/60000
Start-Service traffic66
```

traffic66 tourne en service Windows : `Stop-Service traffic66` et l’arrêt de Windows l’arrêtent proprement, et le journal va dans `traffic66.log` du répertoire de données. Une installation configurée auparavant en tâche planifiée continue de fonctionner, mais arrêter la tâche termine le programme sur-le-champ ; pour passer au service, lancez `Unregister-ScheduledTask -TaskName traffic66` puis les lignes ci-dessus.

### En service : macOS

Décompressez dans `/usr/local/traffic66`, retirez l'attribut de quarantaine, lancez `traffic66 passwd -data "/Library/Application Support/traffic66"`, puis démarrez-le par un LaunchDaemon dont les `ProgramArguments` sont le programme, `-data` et ce répertoire, avec `RunAtLoad` et `KeepAlive`.

<a id="3-users-and-passwords"></a>

## 3. Utilisateurs et mots de passe

Une nouvelle installation se connecte en tant que `admin` / `traffic66`, et
la première connexion demande un nouveau mot de passe avant d'afficher quoi
que ce soit d'autre (la démo garde `traffic66`). Ensuite, **Compte**, en bas
du menu, change votre mot de passe ; l'administrateur (`admin`) y ajoute et
supprime aussi des utilisateurs et réinitialise leurs mots de passe. La
connexion via LDAP / Active Directory est aussi possible ([plus bas](#connexion-par-ldap--active-directory)).

Les utilisateurs sont enregistrés sous forme de hachages salés dans
`password` dans le répertoire de données. La même chose se fait sur la
machine traffic66 avec une seule commande (ajoutez `-data …` si traffic66
tourne avec cette option) :

| Pour | Commande |
|---|---|
| Changer le mot de passe de `admin` | `traffic66 passwd` |
| Ajouter l'utilisateur `alice`, ou changer son mot de passe | `traffic66 passwd -user alice` |
| Supprimer l'utilisateur `alice` | `traffic66 passwd -user alice -delete` |
| Lister les utilisateurs | `traffic66 passwd -list` |

Les changements s'appliquent aussitôt. Hormis la gestion des utilisateurs, tous
les utilisateurs ont les mêmes droits. Pour les scripts et les conteneurs, `TRAFFIC66_PASSWORD=…` (ou `-password`) n'accepte pour cette exécution que `-user`
avec ce mot de passe ; les comptes du fichier de mots de passe restent intacts
mais ne servent pas, et les utilisateurs et mots de passe ne peuvent être modifiés
ni dans l'interface web ni par `/api/users` (ils répondent `409 accounts_fixed`). Cinq mauvais mots de passe en une minute bloquent
l'adresse pendant une minute.

L'option `-password` fait la même chose pour un lancement, mais elle est déconseillée : un mot de passe sur la ligne de commande se voit dans la liste des processus, utilisez donc `TRAFFIC66_PASSWORD` ou le fichier de mots de passe. Il en va de même pour `traffic66 tui -password`.

<a id="4-send-flows-from-your-devices"></a>

### Connexion par LDAP / Active Directory

Les installations disposant d'une licence Enterprise ou MSP peuvent laisser chacun se connecter avec son compte de l'annuaire. On le règle en tant qu'`admin` dans **Paramètres → Authentification externe**, ou en ligne de commande :

```
# Active Directory
TRAFFIC66_LDAP_PASSWORD='…' traffic66 serve \
  -ldap ldaps://dc1.corp.example \
  -ldap-bind-dn "CN=svc-traffic66,OU=Service,DC=corp,DC=example" \
  -ldap-base "DC=corp,DC=example" \
  -ldap-group "CN=NetOps,OU=Groups,DC=corp,DC=example" \
  -ldap-admin-group "CN=NetOps-Admins,OU=Groups,DC=corp,DC=example"

# OpenLDAP: the same with -ldap-preset openldap
```

| Option | |
|---|---|
| `-ldap` | `ldaps://host` (port 636), ou `ldap://host` (389), chiffré ensuite par StartTLS |
| `-ldap-bind-dn` | un compte de service autorisé à lire les personnes et les groupes ; son mot de passe vient de `-ldap-bind-password-file`, `-ldap-bind-password-cmd` ou `TRAFFIC66_LDAP_PASSWORD` |
| `-ldap-base` | où chercher les personnes |
| `-ldap-group` | ses membres peuvent se connecter ; vide, laisse entrer quiconque le filtre d'utilisateur trouve |
| `-ldap-admin-group` | ses membres se connectent en administrateurs |
| `-ldap-preset` | `ad` (par défaut) ou `openldap` : les filtres ci-dessous |
| `-ldap-user-filter`, `-ldap-group-filter`, `-ldap-name-attr` | pour changer les filtres du préréglage |
| `-ldap-ca` | une autorité de certification PEM pour le certificat de l'annuaire, quand celle du système ne le couvre pas |
| `-ldap-insecure` | autorise `ldap://` sans StartTLS ; les mots de passe traversent alors le réseau en clair |

Les réglages enregistrés sur la page sont gardés dans `ldap.json` dans le
répertoire de données (lisible seulement par l'utilisateur de traffic66, car il
contient le mot de passe du compte de service) et l'emportent dès lors sur les
options. **Tester** sur la page déroule une connexion pas à pas (connexion,
compte de service, recherche de l'utilisateur, mot de passe, groupes) et montre
où elle s'arrête, avant que rien ne soit enregistré.

Déroulement d'une connexion : le compte de service trouve l'unique entrée qui
correspond au nom saisi (`sAMAccountName` ou `userPrincipalName` sur AD, `uid` sur
OpenLDAP ; les comptes AD désactivés ne sont pas trouvés), traffic66 vérifie le
mot de passe en se liant en tant que cette entrée, puis cherche la personne dans les groupes.
Les groupes AD comptent quelle que soit la profondeur d'imbrication. Un nom trouvé deux fois, un
mot de passe vide et une personne dans aucun des groupes sont refusés.

- Un nom qui est aussi un compte local désigne toujours le compte local ;
  l'annuaire n'est pas interrogé. `admin` reste local, et c'est par lui qu'on entre quand
  l'annuaire est en panne.
- Les utilisateurs de l'annuaire se connectent avec le nom que l'annuaire leur donne, donc
  `Alice` et `alice@corp.example` sont la même personne.
- Une personne désactivée ou retirée du groupe perd sa session dans les
  cinq minutes. Si l'annuaire est injoignable, les sessions continuent et
  les nouvelles connexions en sont informées.
- Les administrateurs de l'annuaire peuvent modifier l'installation, mais pas les comptes
  locaux ni les réglages de l'annuaire : ceux-ci restent au `admin` local.
- Si la licence prend fin, la connexion par l'annuaire s'arrête ; les comptes locaux et
  tout le reste continuent de fonctionner.
- Les modes de connexion qu'utilise un programme (jetons d'API, authentification Basic) sont réservés aux
  comptes locaux.

## 4. Envoyer les flux depuis vos équipements

`192.0.2.50` est traffic66, `192.0.2.1` l'équipement. Réglez le timeout
actif à 60 secondes, laissez les équipements NetFlow/IPFIX exporter leurs
options d'échantillonneur et échantillonnez **chaque interface en entrée**
(ou seulement les interfaces de bordure) : chaque paquet compte alors une
seule fois. Taux sFlow : environ 1:1000 pour 1 Gb/s, 1:4096 pour 10 Gb/s,
1:8192 pour 40/100 Gb/s.

Configuration pour Cisco, Huawei, H3C, Juniper, Arista, MikroTik et softflowd : [Exemples → Configuration des équipements](#device-configuration).

<a id="5-check-that-flows-arrive"></a>

## 5. Vérifier que les flux arrivent

**Paramètres** liste en quelques secondes chaque équipement qui envoie quoi
que ce soit : protocole, taux d'échantillonnage, pertes, les interfaces
qu'il échantillonne et ce qu'il faut corriger quand l'état n'est pas vert.
Les pertes sFlow se répartissent entre les pertes en chemin (augmentez
`net.core.rmem_max` si `netstat -su` montre des erreurs de tampon) et les
échantillons que l'équipement a lui-même abandonnés.

Juste après le démarrage, une courte attente est normale : les graphiques ont environ une minute de retard, les données NetFlow v9/IPFIX attendent le modèle de l'équipement, et les enregistrements d'un équipement qui n'a pas encore envoyé son taux d'échantillonnage sont conservés jusqu'à 5 minutes (`-sampling-wait`), puis comptés en 1:1 et signalés ici.

![Paramètres : chaque équipement avec son protocole, son échantillonnage, ses pertes et ce qu'il faut corriger](images/sources.png)

Un équipement manque ? Lancez `sudo tcpdump -ni any udp port 6343 or udp port 2055
or udp port 4739` : rien ne s'affiche, c'est le routage, un pare-feu ou la
configuration de l'équipement ; des paquets arrivent mais rien dans
**Paramètres**, c'est le pare-feu local ou `-listen`.
`traffic66 simulate -to 192.0.2.50` depuis une autre machine teste le
chemin avec des équipements simulés.

<a id="6-interfaces-and-counters"></a>

## 6. Interfaces et compteurs

Les chiffres de flux sont des estimations (échantillons × taux
d'échantillonnage). **Contrôle des interfaces** les compare aux compteurs
d'interface de l'équipement (compteurs sFlow, ou SNMP via une ligne `snmp`
dans Noms) et explique pourquoi ils diffèrent : interfaces non
échantillonnées, le même trafic échantillonné deux fois, pertes en chemin
ou taux d'échantillonnage inconnu. Chaque interface a un graphique en bits/s
et un en paquets/s, entrée en vert et sortie en bleu, compteurs en
pointillés.

Sur chaque ligne, **✎** définit un nom et une courte étiquette (comme
*uplink*) et **☆** en fait l'interface par défaut (★), sur laquelle les
pages s'ouvrent.

Un équipement qui n'échantillonne que certaines interfaces montre aussi
l'autre extrémité de ces flux. Ces **interfaces d’en face** sont listées en
dernier en petits caractères gris : elles ne contiennent que le trafic
passant par l'interface échantillonnée. L'interface échantillonnée est
connue grâce à la source de données sFlow ou au champ flowDirection
(IPFIX 61) ; à défaut, c'est l'interface qui porte 90 % du trafic de
l'équipement.

![Contrôle des interfaces : trafic de chaque interface, et l'estimation des flux à côté du compteur de l'équipement](images/interfaces.png)

traffic66 utilise déjà le taux appliqué par l'équipement, attend les taux
inconnus, compense les pertes d'export, répartit les longs flux sur leurs
minutes et ajoute 18 octets par paquet de surcoût Ethernet à NetFlow/IPFIX
(`-l2-overhead`).

<a id="7-names-countries-and-threat-lists"></a>

## 7. Noms, pays et listes de menaces

Cliquez sur n'importe quelle adresse et choisissez **Nommer…**, ou utilisez
**Inventaire**. Les noms sont enregistrés dans `inventory.txt` dans
le répertoire de données :

```
net    10.10.0.0/16    Office LAN                  # your networks
net    203.0.113.0/24  Public servers country=JP    # country: lines on the world map
device 192.0.2.1       Core router
device 192.0.2.9       Branch firewall unsampled    # exports every packet
iface  192.0.2.1 3     ISP uplink speed=1000000000 tag=uplink default
host   10.10.3.27      Finance PC
snmp   192.0.2.1       public                       # read counters over SNMPv2c
snmp   192.0.2.9       s3cret  10.99.0.9:161        # other management address
product Shop vip=203.0.113.10,203.0.113.11  # facturés ensemble (Enterprise, MSP)
```

Les plages privées sont toujours les vôtres. Les changements s'appliquent
avec **Enregistrer**, sans redémarrage.

Les pays et les réseaux (AS) fonctionnent d'emblée avec les bases gratuites
Lite de DB-IP ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), "IP
Geolocation by DB-IP", [db-ip.com](https://db-ip.com)) ; **Paramètres** les
met à jour, ou accepte à leur place des fichiers MaxMind GeoLite2, IPinfo
Lite ou IPtoASN. Contours de la carte : [Natural Earth](https://www.naturalearthdata.com).

![Géographie et réseaux : trafic distant par pays sur une carte du monde](images/geo.png)

Les listes de menaces se téléversent dans **Paramètres → Sources de renseignement** : un fichier ou un texte collé avec une adresse, un réseau ou un numéro d’AS (`AS64500`) par ligne, ou un export CSV, dont la première adresse de chaque ligne est prise. Une liste s’applique aussitôt aux flux qui arrivent ensuite et peut porter une note et une date d’expiration, après laquelle elle ne correspond plus. traffic66 ne télécharge jamais de liste. Les **Adresses de confiance** de la même page ne correspondent à aucune liste, comme vos propres scanners ou serveurs DNS. Un fichier placé dans `<data>/threats/<name>.txt` est aussi lu au démarrage. Les correspondances apparaissent dans **Menaces**, avec le pays/la région et le réseau (AS) de l’extrémité distante. **Recherche rétroactive** applique une liste aux enregistrements de flux des 30 derniers jours, de sorte que les contacts antérieurs au téléversement sont aussi trouvés (Enterprise, MSP).

![Menaces : un hôte interne qui envoie des données à une adresse figurant sur une liste de menaces](images/threats.png)

<a id="8-using-the-web-ui"></a>

## 8. Utiliser l'interface web

Chaque valeur de chaque page est cliquable : **Afficher seulement ceci** /
**Exclure ceci** (les filtres s'appliquent à toutes les pages), **Voir ses
enregistrements de flux**, **Voir les détails** (une page consacrée à un
hôte ou à un service), **Nommer…**, **Rechercher en ligne**, **Copier**.

| Page | Ce qu'elle montre |
|---|---|
| Vue d'ensemble | Bande passante actuelle, trafic sur la plage, hôtes internes et distants actifs, et concordance des flux avec les compteurs des équipements ; bande passante par application (total, entrant ou sortant) par rapport à hier ou à la semaine dernière ; sens du trafic et protocoles ; principaux clients et services ; détections ; état de la collecte |
| TOP | Les 66 premières conversations, triables par n'importe quelle colonne, ou regroupées par application, réseau, segment, équipement, encapsulation, VLAN ; les 33 interlocuteurs principaux |
| Détails du trafic | Graphiques en anneaux : serveurs et leurs clients (ou l'inverse), et services |
| Chemins du trafic | Hôte → application → pays, ou client → service → serveur, ou par réseau |
| Contrôle des interfaces | Chaque interface dans le temps face à ses compteurs ; noms, étiquettes, interface par défaut |
| Enregistrements de flux | Les flux individuels, en direct toutes les 5 secondes ou sur n'importe quelle plage de temps |
| Détections, Menaces | Ce qui demande votre attention ([ci-dessous](#findings)) ; trafic avec des adresses listées |
| Géographie et réseaux | Une carte du monde par pays, les réseaux (AS) dans le temps |
| Intégrations | Envoi des détections vers un collecteur syslog ([plus bas](#sending-findings-to-a-collector)) et liens pour d'autres plateformes ; avec les licences Enterprise et MSP |
| Paramètres | Onglets : **Paramètres** (équipements, échantillonnage, pertes, SNMP, bases de données), **Inventaire** (noms), **Compte**, **Enregistrement et achat** (numéro d'installation, licence, logo) |
| Analyse hors ligne de pcap, Nettoyage des données | Fichiers de capture ([ci-dessous](#9-offline-pcap-terminal-ui-local-capture)) ; suppression des anciennes données |

Au-dessus des pages : **Interface** (toutes, ou une interface échantillonnée ;
les pages de trafic ne montrent alors que le trafic qui la traverse), la plage
de temps (15 ou 30 minutes, 1, 6, 12 ou 24 heures, 7 ou 30 jours, ou
personnalisée; les boutons affichent 15M, 30M, 1H, 6H, 12H, 1D, 1W, 30D : M
minutes, H heures, D jours, W semaines), le rafraîchissement automatique
(toutes les 20 secondes à 5 minutes selon la plage) et **Copier le lien** pour
la vue exacte. La langue et le thème de couleurs (Clair, Noir, Sarcelle,
Orange, Minuit ; le bouton passe au suivant) se trouvent en haut du menu, sous
le logo, avec la version et l'état de l'enregistrement. Les graphiques
s'arrêtent là où les données sont complètes : avec NetFlow/IPFIX, aussi tard
que les équipements exportent (2 minutes au plus). Les plages de plus de 6
heures commencent à une heure pile ; une interface sur 7 ou 30 jours lit le
détail des flux, c'est donc plus lent et cela ne remonte que jusqu'où le
détail est conservé.

![TOP : les 66 premières conversations, triables par n'importe quelle colonne](images/topn.png)

![Détails du trafic : les serveurs avec leurs clients, et les services avec leurs serveurs, en graphiques en anneaux](images/traffic.png)

![Détails d'un hôte : les détections qui le concernent, son trafic, avec qui il communique, services, pays et derniers flux](images/detail.png)

![Chemins du trafic : quel hôte utilise quelle application vers quel pays](images/paths.png)

![Vue d'ensemble en chinois](images/overview-zh.png)

<a id="findings"></a>

### Détections

Vérifiées toutes les 5 minutes sur les 10 dernières ; ce qui dure une heure
forme une seule détection qui grandit.

| Détection | Ce que cela signifie |
|---|---|
| Scan, scan de ports | Petites sondes vers de nombreux hôtes sur un port, ou vers de nombreux ports d'un hôte |
| Essais de mots de passe | De nombreuses connexions courtes vers un service de connexion |
| Mouvement latéral | Partage de fichiers ou administration à distance vers des hôtes internes qui ne l'avaient jamais proposé |
| Envoi inhabituel | 100 Mo en 10 minutes vers une nouvelle adresse, trois fois ce qui est revenu |
| Inondation | 20 000+ petits paquets/s vers une adresse, dix fois son débit habituel |
| Liste de menaces | Trafic avec une adresse listée |
| Politique pays/régions | Trafic avec un pays/une région défini(e) dans **Paramètres → Sources de renseignement** ; une connexion venant de là compte dès que l’hôte interne y répond (Enterprise, MSP) |

Depuis votre réseau, leur gravité est élevée ; depuis internet, faible.
**Traité** ferme une détection, **Fausse alerte** la fait taire pour de
bon. Les mouvements latéraux et les envois demandent une journée
d'historique. À travers un échantillonnage 1:4096, l'attaque de la démo est
entièrement détectée ; de très petits scans peuvent se cacher derrière
l'échantillonnage.

**Limites de trafic (Enterprise, MSP).** Ajoutez des lignes `watch` à l'inventaire pour être prévenu quand une ligne de produit ou une adresse sort de ses limites : `watch Shop min=20M drop=50% for=10m`, `watch 203.0.113.10 dir=in max=2G`. Le nom est une ligne de produit ou une adresse ; `max` et `min` sont en bits par seconde (avec k, M ou G) ; `surge` et `drop` sont des pourcentages au-dessus ou en dessous du même moment une semaine plus tôt ; `dir` vaut `in`, `out` ou `total` (par défaut) ; `for` est le nombre de minutes pendant lesquelles la limite doit tenir, de 5 à 60 (10 par défaut). Chaque limite franchie donne une détection (haute pour un plancher ou une chute, moyenne pour un plafond ou un pic), envoyée au collecteur comme les autres, suivie d'une détection « de retour dans les limites » au retour à la normale. Rien n'est dit tant qu'aucun flux n'arrive. Un pic ou une chute est jugé par rapport à la médiane de la même heure des quatre dernières semaines (il faut au moins une semaine antérieure et une référence d'au moins 100 kbit/s). Une détection indique avec qui allait le trafic (les adresses et ports qui ont le plus varié), reste une seule détection tant que la limite est franchie et ne se ferme qu'après être revenue avec 10 % de marge ; la détection « de retour dans les limites » indique la durée et le pic. L'onglet « Limites de trafic » de la page Intégrations montre l'état de chaque règle, suggère des limites d'après les 30 derniers jours et essaie une limite sur les 7 derniers jours (Tester) avant de l'ajouter.

**Alertes par e-mail et webhook (Enterprise, MSP).** L'onglet Alertes de trafic de la page Intégrations surveille de lui-même les adresses isolées les plus chargées et envoie un e-mail et un webhook quand l'une d'elles monte ou chute brutalement, et rien d'autre. Les adresses surveillées sont les VIP de produit (les adresses `vip=` des lignes `product`) dont l'heure la plus chargée des 7 derniers jours a atteint environ le seuil (3 Gbit/s par défaut) ; elles sont choisies de nouveau une fois par jour, les plus chargées d'abord, 200 au plus. Chacune est jugée comme une règle de hausse ou de chute : par rapport à la médiane de la même heure sur les quatre dernières semaines, si bien qu'une adresse chargée le jour et calme la nuit n'est jugée qu'aux heures où elle dépasse habituellement le seuil. Par défaut : une hausse de 100 %, une chute de 50 %, tenues 10 minutes ; les quatre valeurs se modifient. Au plus 30 messages partent par heure (modifiable) ; les alertes au-delà sont comptées et résumées en un message dès que l'heure le permet. Aucun message n'est envoyé au retour à la normale. Une chute n'est pas signalée tant qu'un équipement qui exporte habituellement à cette heure (au moins 1 % du trafic aux mêmes heures une semaine plus tôt) n'envoie aucun enregistrement, afin qu'un exportateur arrêté ne passe pas pour une baisse de trafic. Une adresse qui a sa propre ligne `watch` est laissée à cette ligne. Les e-mails passent par votre serveur SMTP (TLS, STARTTLS ou aucun, avec ou sans identifiant) ; le webhook envoie du JSON, ou le message texte de WeCom, DingTalk, Feishu ou Slack (DingTalk avec signature n'est pas pris en charge ; utilisez son réglage de sécurité par mot-clé ou par IP). **Tester** envoie un message par les deux voies. Les réglages sont gardés dans `notify.json` dans le répertoire de données, lisible seulement par l'utilisateur du service, puisqu'il contient le mot de passe SMTP. Lus avec un jeton d'API, les réglages ne montrent que l'hôte du webhook, et une erreur d'envoi ne nomme que l'hôte, car l'adresse d'un webhook de messagerie contient sa clé. L'adresse de métadonnées d'une machine cloud (169.254.169.254 et le reste de 169.254.0.0/16, fd00:ec2::254, 100.100.100.200) est refusée comme serveur de messagerie ou webhook, y compris quand un nom y mène, et un webhook qui répond par une redirection voit cette réponse prise comme résultat : la redirection n'est pas suivie. Les messages sont en anglais.

**Rapport programmé par e-mail (Enterprise, MSP).** L'onglet Rapport programmé de la page Intégrations envoie par e-mail la page de rapport de la veille, de la semaine précédente (lundi à dimanche) ou du mois précédent à une heure choisie de l'horloge du serveur, par le serveur de messagerie réglé dans l'onglet Alertes de trafic, à ses propres destinataires ou, à défaut, à ceux des alertes. L'e-mail est en texte simple : le total, la moyenne, le pic et le 95e percentile du trafic, les flux et les hôtes internes, le 95e percentile des 20 interfaces les plus chargées, les principaux hôtes, applications et pays/régions, et le nombre de détections par gravité. Le premier rapport après l'activation est celui de la période complète suivante. Un rapport qui n'a pas pu partir est retenté une demi-heure plus tard, et un rapport échu pendant que traffic66 était arrêté est envoyé au redémarrage, pour la dernière période seulement. **Envoyer le dernier maintenant** envoie aussitôt la dernière période complète. Les réglages sont gardés dans `report-mail.json` dans le répertoire de données.

![Détections : chaque étape d'une attaque, trouvée à travers un échantillonnage sFlow 1:4096](images/findings.png)

<a id="9-offline-pcap-terminal-ui-local-capture"></a>

### Statistiques de trafic et comptes en lecture seule

**Facturation** affiche tous les objets de facturation côte à côte : cartes de synthèse (total, entrant, sortant, trafic interne, nombre d'objets, période précédente), une tendance et un tableau regroupé par ligne de produit, IP, sous-réseau ou tous les objets, avec part, période précédente, évolution et 95e percentile par ligne. La fenêtre est aujourd'hui, 7 ou 30 jours, ce mois-ci, le mois dernier ou une plage libre ; la granularité est par jour ou par mois. Les lignes se cherchent, se trient et ouvrent leur détail par jour, la répartition des membres et les relevés gelés. Une ligne de produit regroupe des VIP facturées ensemble : dans l'inventaire, `product <nom> vip=203.0.113.10,203.0.113.11` (une adresse n'appartient qu'à une ligne). Les lignes se regroupent par ligne de produit, groupe d'IP (une ligne `net` de l'inventaire), IP unique, sous-réseau ou tous les objets, cinquante par page. Le champ de recherche ouvre une facture directement : une IP unique, plusieurs IP facturées ensemble ou une plage CIDR ; une saisie presque juste est refusée avec l'orthographe utilisable la plus proche. Un membre d'un groupe mène à cette IP unique, avec un fil d'Ariane pour revenir.

**Exporter** écrit les mêmes chiffres dans un fichier : CSV ou JSON, tout le regroupement ou un fichier par groupe dans un zip, sous un nom de fichier choisi — `{object}`, `{group}`, `{month}`, `{date}`, `{from}` et `{to}` sont remplis, et un nom inutilisable est refusé avec une suggestion. Le fichier porte sa base de comptage (entrant + sortant, trafic interne compté une fois, enregistrements de flux échantillonnés, fenêtre et complétude), pour dire encore ce que ses chiffres signifient hors de la page. Un mois terminé est aussi gelé par ligne de produit en **relevé mensuel** (chiffres horaires, SHA-256, jamais réécrit), listé sous le tableau pour téléchargement, impression et contrôle. La facturation vient avec les licences Enterprise et MSP ; un sous-réseau entier peut aussi être facturé.

**Tarification.** Une ligne de produits peut porter son prix sur sa ligne d'inventaire ; la page Facturation montre alors les montants à côté des volumes : cumulé sur la période, prévision en fin de période et facture de la période précédente. `product Public web vip=203.0.113.5 billing=95 commit=300Mbps price=3000/Mbps` facture le 95e percentile des échantillons de cinq minutes — les 5 % les plus élevés du mois mis de côté, chaque échantillon lisant le plus élevé de l'entrant et du sortant (`dir=max`, par défaut ; aussi `dir=in`, `dir=out`, `dir=sum`) — l'engagement étant le plancher toujours facturé. `product Shop vip=203.0.113.10 billing=volume included=1TB price=10/GB` facture le volume total (`dir` vaut entrant+sortant par défaut), le volume inclus gratuit et le reste au GB. `tiers=10TB:10,50TB:8,*:6` (volume) ou `tiers=100Mbps:3000,*:2000` (95e) tarife le dépassement par tranches au lieu d'un prix unique. `pool All services members=Shop,Public_web billing=95 commit=500Mbps price=2500/Mbps` facture plusieurs lignes de produits et adresses seules comme un tout : les échantillons sont d'abord fusionnés, puis la valeur est prise, et l'engagement ou le volume inclus est partagé ; un nom de membre écrit un espace `_`, et les lignes membres ne montrent aucun montant propre, rien n'est facturé deux fois. `currency ¥` (ou `currency $ 2`) dit comment les montants s'écrivent ; le yen sans décimales est le défaut. Les échantillons de cinq minutes ne sont gardés que pour les objets tarifés, 13 mois ; une ligne sans champs de facturation montre les volumes et son 95e, et aucun montant n'est deviné.

**Facturation des clients.** La page Facturation des clients (dans la navigation, avec les licences Enterprise et MSP) facture les clients par contrat. Un client a une devise, un taux de taxe et un fuseau horaire ; un contrat nomme les produits qu'il facture, son début et sa fin, le jour où un cycle commence, et ses lignes : une mesure (95e percentile, pic, moyenne ou volume total), un sens, une unité, un minimum, des tranches de prix, des frais fixes et des remises. Un cycle peut être prévisualisé pendant qu'il court. Une fois terminé, il est gelé : la facture, avec les mesures qui la fondent, est écrite une seule fois avec un SHA-256 et ne change jamais ; une correction est une nouvelle version, un retrait une annulation, les deux avec un motif. Une facture qui repose sur des mesures incomplètes n'est gelée que sur demande, avec un motif qui l'accompagne. Le journal d'audit chaîne chaque modification, et la page vérifie la chaîne et chaque fichier. Les factures s'exportent en CSV ou JSON et s'impriment sur une page A4. Tout est conservé dans le dossier `billing` du répertoire de données et entre dans une sauvegarde.

**Coût amont.** Les administrateurs voient sur la même page une seconde rangée d’onglets pour ce que coûte la bande passante : **Fournisseurs**, **Liens**, **Contrats de coût**, **Relevés**, **Marge** et un journal d’**Audit** à part. Un lien est une interface d’un équipement — le port d’un opérateur amont, un port de point d’échange. Un contrat fournisseur nomme des liens là où un contrat client nomme des produits, et il est tarifé selon les mêmes règles (mesure, sens, minimum, paliers, frais, remises) à partir des débits mesurés du lien ; ses cycles se prévisualisent, se figent, se corrigent et s’annulent comme des factures, et un cycle figé montre un graphique des débits mesurés avec la marque du centile. Pour cela, les compteurs d’interface sont conservés 13 mois sous forme de débits par tranches de 5 minutes ; une tranche que les compteurs ont couverte à moins de la moitié (collecte arrêtée, compteur remis à zéro) ne sert pas de mesure. **Factures fournisseur :** la facture que le fournisseur a envoyée pour un cycle peut être enregistrée à côté de celle calculée ici, et l’écart est affiché en montant et en pourcentage (vert sous 1 %, orange sous 5 %). **Marge** prend un jour et, pour chaque cycle de contrat qui le contient, met en regard le chiffre d’affaires des clients et le coût des fournisseurs ; le coût est réparti entre les clients selon le trafic que chacun a porté, et le coût qu’aucun trafic client n’a porté est indiqué comme non réparti. Les montants sont additionnés dans la devise du premier fournisseur ; un montant dans une autre devise est listé à part, sans conversion. Tout est conservé dans le dossier `cost` du répertoire de données et fait partie de la sauvegarde ; comme la facturation des clients, il faut la licence Enterprise ou MSP.

Dans **Intégrations**, l'administrateur peut donner à un métier un compte en lecture seule lié à une VIP ou à une ligne de produit. Il se connecte comme tout compte, mais ne voit que les statistiques de trafic de cet objet : une fenêtre de 14 jours au plus, 60 requêtes par minute au plus, aucune autre page et aucune modification. Il ne peut pas changer son propre mot de passe ; l'administrateur le réinitialise. Il peut exporter ses propres chiffres et télécharger les relevés gelés de sa ligne ; le serveur limite chaque réponse à l'objet lié, quel que soit le regroupement demandé.

## 9. Analyse hors ligne de pcap, interface terminal, capture locale

**Analyse hors ligne de pcap** montre des captures de paquets (pcap,
pcapng) avec les mêmes pages, à part des données en direct :
`traffic66 a.pcap b.pcapng` démarre sur 127.0.0.1 et ouvre le navigateur
(jusqu'à 3 fichiers, 3 Go ; Ctrl+C supprime les données importées), ou
importez sur cette page jusqu'à 3 fichiers de 50 Mo. Un seul fichier est
analysé à la fois, chacun dans sa propre base de données : **Analyser** sur
la ligne d'un fichier l'affiche sur toutes les pages, et la barre du haut
passe à un autre. L'analyse porte sur les flux, pas sur le contenu des
paquets. Les fragments IP ne sont pas réassemblés : les fragments qui suivent le premier ne portent pas de ports et apparaissent comme un flux à part. La plage de temps vient des horodatages des paquets eux-mêmes ; les appels d'API passent des `from` et `to` qui la couvrent.

![Analyse hors ligne : fichiers de capture avec leurs paquets, flux et période](images/sandbox.png)

**Interface terminal** : `traffic66 tui` sur la machine traffic66, ou
`TRAFFIC66_PASSWORD=… traffic66 tui -server http://192.0.2.50:8066 -user admin`.
Trois pages : **1 Top** (clients, serveurs, applications, ports, réseaux (AS) et pays/régions par débit ; ← → pour changer, Entrée pour les actions), **2 Interfaces** (débit, utilisation et rapprochement par équipement et interface, avec l'échantillonnage et la perte de chaque équipement ; Entrée déplie la tendance et les hôtes/applications principaux) et **3 Recherche** (enregistrements de flux pour des filtres comme `ip:10.0.0.5 net:10.0.0.0/8 asn:13335 port:443 cc:US dev:192.0.2.1`). Touches : `/` filtre, Retour arrière/`c` retirer/effacer, `t` période (5 min à 24 heures), `u` bits/s, octets ou paquets/s, `p` pause, `+`/`-` intervalle de rafraîchissement, `w` ouvre la même vue dans le navigateur, `?` aide, `q` quitter ; `-lang` choisit la langue et `NO_COLOR` désactive les couleurs.

![Interface terminal : Top](images/tui-top.png)

![Interface terminal : interfaces](images/tui-interfaces.png)

**Capture locale** construit des flux à partir d'une interface locale,
idéalement un port relié au port miroir d'un switch : `traffic66 interfaces`
les liste, `-capture eth1` capture. Sous Windows :

```
traffic66.exe interfaces          # list the network cards: name, number, address
traffic66.exe -capture Wi-Fi      # capture on the wireless card (or by number: -capture 2)
```

Linux demande root ou `setcap cap_net_raw,cap_net_admin+ep`, macOS root,
Windows [Npcap](https://npcap.com). Les flux capturés proviennent de
l'équipement `127.0.0.1`. La capture locale n'a ni interfaces ni compteurs
d'équipement, le **Contrôle des interfaces** n'a donc rien à comparer pour
elle.

<a id="sending-findings-to-a-collector"></a>

### Envoyer les détections à un collecteur

Une installation disposant d'une licence Enterprise ou MSP peut envoyer chaque détection à un collecteur syslog dès sa première apparition :

```
traffic66 serve -syslog siem.example.com:514 -syslog-format cef
```

`-syslog-transport` vaut `udp`, `tcp` ou `tls` ; `-syslog-min-sev` est la gravité minimale à envoyer ; `-syslog-url https://traffic66.example.com` ajoute à chaque message un lien vers la détection. `-syslog-ascii` échappe tout ce qui n’est pas ASCII, pour les collecteurs qui abîment l’UTF-8.

Le format est un choix, car ce qui s’analyse tout seul dépend de ce que vous utilisez déjà :

| `-syslog-format` | lu sans écrire d’analyseur par |
|---|---|
| `cef` (par défaut) | ArcSight, QRadar, Splunk, Graylog, Elastic, Wazuh |
| `leef` | QRadar, nativement |
| `json` | Elastic et Splunk — les noms suivent Elastic Common Schema |
| `text` | une personne |

L’enveloppe est RFC 5424 dans tous les cas, et porte l’identifiant de la détection, son type et le taux d’échantillonnage, même quand le corps est du texte brut.

Trois choses rendent ce flux digne d’être compté et pas seulement lu. Le type d’événement (`scan`, `brute`, `exfil` …) est un mot stable qui ne change jamais avec la formulation ou la traduction, si bien qu’un tableau de bord groupé par lui ne casse pas quand une phrase est améliorée. Une détection est **un** événement avec un identifiant, envoyé à sa première apparition et non à chaque passe de détection : une nuit de tentatives de mots de passe fait un incident, pas quarante. Et le taux d’échantillonnage accompagne chaque message : traffic66 détecte sur des données échantillonnées, les octets et paquets sont donc des estimations, et un collecteur qui les additionne sans le savoir produit un chiffre que personne ne peut défendre.

<a id="10-options-and-data"></a>

## 10. Options et données

`traffic66 -h` liste tout. Les plus utilisées :

| Option | Défaut | |
|---|---|---|
| `-data` | `traffic66-data` à côté du programme | répertoire de données |
| `-addr` | `:8066` | interface web ; `127.0.0.1:8066` pour cette machine uniquement |
| `-listen` | `sflow=:6343,netflow=:2055,ipfix=:4739` | collecteurs UDP ; vide pour désactiver |
| `-retention-days` | `7` | jours de détail des flux ; les agrégats sont gardés 180 jours |
| `-min-free` | `auto` | espace libre conservé sur le disque de données ; en dessous, les plus anciens fichiers de flux sont supprimés plus tôt (les synthèses restent) ; `0` désactive |
| `-memory` | `0.10` | part de la RAM pour le cache de la base de données |
| `-sampling-wait` | `5m` | durée pendant laquelle les enregistrements attendent un taux d'échantillonnage |
| `-capture` | | interface locale (répétable) |
| `-no-dns` | | pas de résolution inverse |

Le répertoire de données contient `raw/` (détail, un fichier par heure),
`traffic66.duckdb` (agrégats et compteurs), `password`, `inventory.txt`,
`license.json`, votre logo et les bases de données. Pour sauvegarder, utilisez `traffic66 backup`, et pour restaurer
`traffic66 restore` (voir §12) ; pour mettre à jour, remplacez le fichier du programme. **Nettoyage des données** supprime les données de plus de
7 à 120 jours, ou toutes.
Le nettoyage ne supprime que les données de flux : les chiffres de facturation
et les échantillons du coût amont sont conservés.

<a id="device-locations"></a>

### Emplacement des équipements

Un onglet de la page d’inventaire. Une image de l’origine des flux : pour chaque équipement qui envoie des flux, la salle et la baie où il se trouve, et pour chacun de ses ports l’opérateur et l’identifiant de circuit vers lequel il sort. Les équipements et ports apparaissent d’eux-mêmes à partir des flux ; cliquez sur Modifier pour saisir la salle et la baie de l’équipement et l’opérateur et le circuit de chaque port dans un seul formulaire. Il se remplit une fois et se garde dans `inventory.txt` à côté des noms (`device 192.0.2.1 Core router room=Room_1 rack=A03`, `iface 192.0.2.1 3 Uplink isp=China_Telecom circuit=SH-12345` ; une espace s’écrit `_`). Rien n’y est recherché. Tous les utilisateurs connectés le voient ; l’administrateur le modifie.

<a id="licence"></a>

### Licence

Source disponible sous deux licences standard ([LICENSING.md](../LICENSING.md)) : la [PolyForm Noncommercial License 1.0.0](../LICENSE.md) pour un usage non commercial (personnel, établissements d'enseignement, associations, recherche, administrations) et la [PolyForm Free Trial License 1.0.0](../LICENSE-FREE-TRIAL.md) pour l'évaluation par une entreprise pendant moins de 32 jours. Tout autre usage, y compris l'utilisation en production par une entreprise, nécessite une licence commerciale. Rien n'est jamais désactivé. Le bas de chaque page affiche le numéro d'installation ; envoyez-le à l'auteur et placez le `license.json` reçu en retour dans le répertoire de données. Contact : <route66traffic66@gmail.com>.

Un administrateur peut aussi l'installer depuis la page : **Paramètres →
Enregistrement et achat**, collez le contenu de `license.json` ou choisissez
le fichier, puis **Installer**. Elle est vérifiée avant toute écriture ; une
licence refusée indique pourquoi.

<a id="11-security-troubleshooting"></a>

**Éditions.** Standard retire la mention d'évaluation et rend l'utilisation en production légale ; elle permet aussi 10 comptes. Enterprise ajoute les pages Détections, Statistiques de trafic, Vérification des interfaces et Inventaire, ainsi que les comptes en lecture seule, les graphiques intégrés, un logo à vous, la sortie syslog et la connexion LDAP / AD. MSP ajoute la marque blanche. Comptes web locaux : 3 sans enregistrement, 10 avec Standard, sans limite avec Enterprise et MSP ; les comptes en lecture seule et les connexions LDAP / AD ne sont pas comptés.

**Marque blanche.** Avec une licence qui l'inclut (MSP, ou ajoutée à une autre), un administrateur peut définir le nom de produit et l'adresse d'aide du client dans **Enregistrement et achat → Marque blanche**. Tous sauf les administrateurs voient alors ce nom au lieu de traffic66 – dans les pages, le titre du navigateur, les graphiques intégrés et les noms des fichiers exportés – et ne voient plus la version, la licence ni ce manuel. Le programme, ses options, fichiers, journal et noms de métriques gardent les leurs.

## 11. Sécurité et dépannage

Derrière un proxy inverse, voir [Proxy inverse](#reverse-proxy).

Une installation neuve sert l'interface web en HTTPS avec un certificat
auto-signé qu'elle fabrique elle-même. Une installation existante garde son
schéma lors de la mise à niveau. Dans tous les cas, toute installation,
enregistrée ou non, peut servir le HTTPS elle-même :

```
traffic66 serve -tls                                  # a certificate kept in the data directory
traffic66 serve -tls-cert fullchain.pem -tls-key key.pem   # your own
```

`-tls` crée un certificat pour chaque nom auquel cette machine répond, le garde
dans le répertoire de données pour qu'il ne change pas d'un redémarrage à
l'autre, le remplace un mois avant son expiration et affiche son empreinte
SHA-256 au démarrage. Personne ne fait confiance à un tel certificat, donc un
navigateur avertit une fois : vérifiez l'empreinte, ou téléchargez
`https://<host>:8066/tls.crt` et ajoutez-le à vos certificats de confiance. La
clé est écrite lisible par son seul propriétaire là où cela a un sens ; sous
Windows, elle est aussi privée que le répertoire de données, qui protège aussi
le fichier de mots de passe voisin. Un proxy devant fonctionne aussi, si vous
préférez y garder le certificat : laissez l'interface web sur cette machine
(`-addr 127.0.0.1:8066`) derrière `caddy reverse-proxy
--from traffic66.example.com --to 127.0.0.1:8066`, ou atteignez-la par un
tunnel SSH. Ce qu'il vaut mieux éviter, c'est le HTTP simple sur toutes les
interfaces, qui fait passer le mot de passe et le cookie de session en clair
sur le réseau. N'autorisez les ports UDP que depuis vos équipements. Les
communautés SNMP sont stockées en clair ; utilisez-en en lecture seule.

HTTPS peut aussi s'activer dans la page : **Réglages → Certificat SSL**. Un certificat auto-signé (créé ici, valable un an, renouvelé tout seul) et un certificat téléversé sont gratuits sur toute installation ; les certificats automatiques Let's Encrypt sont une fonction d'enregistrement. Le même port répond alors en HTTP et en HTTPS, et HTTP peut être redirigé vers HTTPS. Les certificats automatiques exigent que ce serveur soit joignable depuis internet : le domaine doit pointer vers lui et les ports 80 et 443 doivent l'atteindre (redirigez-les s'il est derrière un NAT) — sinon l'autorité ne peut pas vérifier le domaine, utilisez alors un certificat auto-signé ou téléversé. Éteindre HTTPS dans la page supprime le certificat et la clé enregistrés. Si les options `-tls` sont données, elles priment et la page ne fait qu'afficher le certificat en usage. Une nouvelle installation démarre en HTTPS avec un certificat auto-signé ; passez au HTTP en clair dans Paramètres → Certificat SSL, ou démarrez avec `-http` pour forcer le clair pour ce lancement. Une installation existante garde son mode actuel lors d'une mise à jour.

| Symptôme | Solution |
|---|---|
| "en attente du taux d'échantillonnage" | Exportez les options de l'échantillonneur, ou `unsampled` sur la ligne de l'équipement |
| Inférieur aux compteurs | Interfaces non échantillonnées, pertes, ou timeout actif supérieur à 60 s |
| Supérieur aux compteurs | Le même trafic échantillonné sur deux interfaces ou équipements |
| Mot de passe oublié | `traffic66 passwd` sur la machine traffic66 |
| `Conflicting lock is held` | Un autre traffic66 utilise ce répertoire de données |
| `address already in use` | Choisissez d'autres ports avec `-addr` ou `-listen` |
| Windows : "Windows a protégé votre ordinateur" | **Informations complémentaires** → **Exécuter quand même** |

Compiler depuis les sources : Go 1.26 et un compilateur C, puis `CGO_ENABLED=1 go build ./cmd/traffic66`.

<a id="12-install-upgrade-reverse-proxy-monitoring"></a>

## 12. Installation, mise à jour, proxy inverse, supervision

Comment vérifier un téléchargement, mettre à jour sans perdre de données, placer traffic66 derrière nginx, Caddy ou Traefik, et le superviser avec Prometheus.

<a id="verify-a-download"></a>

### Vérifier un téléchargement

Chaque version fournit un fichier `SHA256SUMS`, la liste des logiciels inclus (`traffic66-sbom.cdx.json`, CycloneDX) et une attestation de provenance de GitHub Actions, qui prouve que l’archive a été construite à partir du code de ce dépôt. Dans le dossier des téléchargements :

```
sha256sum -c SHA256SUMS --ignore-missing          # Linux
shasum -a 256 -c SHA256SUMS --ignore-missing      # macOS
gh attestation verify traffic66-linux-amd64.tar.gz -R githubflyideas/traffic66
```

Windows (PowerShell) : `Get-FileHash traffic66-windows-amd64.zip` affiche l’empreinte ; elle doit être égale à la ligne de ce fichier dans `SHA256SUMS`. `gh attestation verify` demande GitHub CLI et reste facultatif.

<a id="upgrade-and-roll-back"></a>

### Mettre à jour et revenir en arrière

Arrêtez traffic66, sauvegardez le répertoire de données, remplacez le fichier du programme et relancez-le. En service Linux :

```
systemctl stop traffic66
/opt/traffic66/traffic66 backup -data /opt/traffic66/traffic66-data -out /opt/traffic66/backup-before-upgrade.tar.gz
tar xzf traffic66-linux-amd64.tar.gz && cp traffic66-linux-amd64/traffic66 /opt/traffic66/
systemctl start traffic66
```

**Sauvegarde.** traffic66 arrêté, `traffic66 backup` écrit le répertoire de données en un seul `.tar.gz` avec un SHA-256 pour chaque fichier, et le relit avant de le garder. `-no-raw` laisse de côté le détail des flux, qui fait l'essentiel de la taille ; les synthèses, et donc les totaux passés et les chiffres de facturation, restent dans la base. `traffic66 restore -check FILE` vérifie un instantané à tout moment. `traffic66 restore FILE` le restaure dans le répertoire de données par défaut quand il est vide (ajoutez `-data DIR` seulement pour un répertoire personnalisé) ; avec `-force`, un répertoire qui contient quelque chose est mis de côté, jamais supprimé. Gardez les instantanés sur un autre disque ou une autre machine.

**Sauvegarde vers S3 en fonctionnement.** Avec `-s3-bucket`, traffic66 se sauvegarde vers Amazon S3, ou vers un stockage compatible S3 avec `-s3-endpoint` (la plupart des stockages auto-hébergés veulent aussi `-s3-path-style`), sans s'arrêter : la base est copiée telle qu'elle était à un instant pendant que la collecte continue, et la copie est envoyée avec les petits fichiers (utilisateurs, licence, facturation, certificats) en un seul `.tar.gz`. Chaque fichier de flux est envoyé une fois ; une sauvegarde ultérieure nomme les fichiers que le stockage a déjà au lieu de les renvoyer, si bien qu'après la première une sauvegarde envoie la base et les heures closes depuis. La copie de la base demande environ sa taille en espace libre sur le disque de données pendant la sauvegarde, en plus de ce que garde libre la protection du disque (`-min-free`) ; sans cette place, la sauvegarde ne démarre pas. Les sauvegardes sont comptées à partir de la plus récente du bucket, donc un redémarrage n'en repousse aucune ; un démarrage seul n'en fait aucune, donc une sauvegarde en retard attend un `-s3-every` entier depuis le démarrage, et une sauvegarde échouée est retentée une demi-heure plus tard. Chaque installation a besoin de son propre dossier (`-s3-prefix`) : une sauvegarde dans un dossier dont la dernière sauvegarde appartient à une autre installation est refusée. Les identifiants viennent de `AWS_ACCESS_KEY_ID` et `AWS_SECRET_ACCESS_KEY` (et `AWS_SESSION_TOKEN` pour des identifiants temporaires). Par défaut, une sauvegarde est faite par jour et les 30 plus récentes sont gardées : `-s3-every` change l'intervalle (`0` n'en fait aucune), `-s3-keep N` garde les N plus récentes (`0` toutes) ; les plus anciennes sont supprimées, et avec elles tout objet dont aucune sauvegarde gardée n'a besoin. Les fichiers de flux du répertoire d'archive ne sont envoyés qu'avec `-s3-archive` ; une restauration les place alors dans le dossier `archive` du répertoire de données, où traffic66 les trouve. Une sauvegarde contient ce que contient le répertoire de données, non chiffré : entre autres les empreintes de mots de passe, la licence, le mot de passe SMTP et le webhook des alertes, et la clé privée du certificat HTTPS ; utilisez un bucket que seule cette installation peut lire, avec chiffrement au repos, et un point d'accès `https://` (avec un point d'accès `http://` simple sur une autre machine, le démarrage et `traffic66 restore` avertissent que les sauvegardes traversent le réseau sans chiffrement). `-s3-sse AES256` fait chiffrer chaque sauvegarde par le stockage avec des clés qu'il gère, `-s3-sse aws:kms` avec une clé KMS (`-s3-sse-kms-key`, ou celle par défaut du compte) ; sans cette option, le réglage par défaut du bucket s'applique, qui est AES256 sur Amazon S3. Un stockage auto-hébergé les refuse s'il n'a pas de chiffrement configuré. Avec `TRAFFIC66_S3_PASSPHRASE`, traffic66 chiffre chaque sauvegarde sur cette machine avant de l'envoyer (AES-256-GCM, avec une clé tirée de la phrase secrète), si bien que le stockage ne contient rien de lisible ; seule la liste des fichiers d'une sauvegarde reste lisible. Dès qu'un dossier contient des sauvegardes chiffrées, une sauvegarde sans la phrase secrète, ou avec une autre, est refusée, et `traffic66 restore` demande la même variable. Gardez la phrase secrète ailleurs que sur cette machine : sans elle, les sauvegardes ne peuvent pas être restaurées. L'activation renvoie une fois chaque fichier de flux, chiffré. `traffic66 restore -s3-bucket BUCKET -s3-list` liste les sauvegardes ; `traffic66 restore -s3-bucket BUCKET` restaure la plus récente (`-s3-backup NAME` une autre) dans un répertoire de données vide, en vérifiant chaque fichier par son SHA-256 avant de mettre quoi que ce soit en place.

Pour revenir en arrière, arrêtez traffic66, remettez l'ancien programme et restaurez la sauvegarde. Une version ne devine jamais des données écrites dans un format plus récent : elle s'arrête avec un message qui nomme la version qui les a écrites. Lancez-la avec un autre répertoire `-data`, ou revenez à la version plus récente. Chaque démarrage journalise quand les données ont été écrites pour la dernière fois par une autre version.

Après une coupure de courant ou un `kill -9`, le démarrage suivant reconstruit les synthèses des dernières heures à partir du détail des flux, si bien que les vues sur 24 heures et plus ne perdent rien, et le journalise.

<a id="reverse-proxy"></a>

### Proxy inverse

traffic66 refuse les connexions et les modifications venant d'une page dont l'adresse ne correspond pas à celle que traffic66 voit, afin qu'aucun autre site ne puisse agir en votre nom. Derrière un proxy inverse, laissez le proxy transmettre le nom d'hôte du navigateur (en-tête `Host`, `X-Forwarded-Host` ou `Forwarded`), ou indiquez à traffic66 son adresse publique :

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com
```

Le port par défaut (`:443` pour https, `:80` pour http) peut être écrit ou omis. traffic66 doit être à la racine de son nom d'hôte, pas sous un chemin comme `/traffic66/`. Quand une requête est refusée pour cette raison, la page de connexion et les autres pages le disent, au lieu de « mot de passe incorrect ». Laissez l'interface web sur cette machine (`-addr 127.0.0.1:8066`) pour qu'on ne l'atteigne que par le proxy.

Les connexions échouées sont comptées par compte et par adresse cliente : cinq échecs en une minute bloquent ce seul compte depuis cette seule adresse pendant une minute, et aucun autre compte. En connexion directe, l'adresse cliente est celle d'où vient la connexion. Derrière un proxy, chaque connexion vient du proxy lui-même ; nommez donc le proxy avec `-trusted-proxies` et faites-lui transmettre `X-Forwarded-For`. traffic66 lit cet en-tête par la fin, où chaque proxy ajoute l'adresse d'où il a été atteint : la dernière adresse qui n'est pas l'un des proxys nommés est le client, si bien qu'une adresse que le client a lui-même écrite dans l'en-tête n'est pas crue :

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com -trusted-proxies 127.0.0.1
```

Les adresses simples et les plages CIDR fonctionnent, séparées par des virgules (`-trusted-proxies 127.0.0.1,10.0.0.0/8`). Sans cette option, traffic66 ne peut pas distinguer les utilisateurs derrière le proxy : les échecs de connexion sur un compte depuis n'importe où derrière le proxy s'additionnent sous l'adresse du proxy, et la limite de débit d'un compte en lecture seule est partagée par tous ceux qui sont derrière. Ne nommez que des proxys que vous contrôlez — l'en-tête d'un pair de confiance est cru sans vérification, donc un pair qui n'est pas vraiment votre proxy pourrait nommer l'adresse cliente qu'il veut. Depuis tout autre pair, l'en-tête est ignoré, d'où sa désactivation par défaut.

Le schéma est transmis de la même façon. Un proxy qui termine le HTTPS et transmet en HTTP simple le dit avec `X-Forwarded-Proto: https` ; traffic66 marque alors le cookie de session Secure, envoie HSTS quand son certificat est de confiance, et laisse passer la requête quand le HTTPS strict est activé (Réglages → Certificat SSL). Cet en-tête est cru d'un proxy sur la même machine (une adresse de bouclage comme `127.0.0.1`) et de ceux nommés dans `-trusted-proxies`, et d'aucun autre pair. `X-Forwarded-Host` et `Forwarded` ne sont crus que de ces mêmes proxys, et pour un en-tête qui liste plusieurs valeurs, c'est la dernière qui compte : c'est celle qu'a ajoutée le proxy placé devant traffic66. Un proxy sur une autre machine est donc nommé là.

**nginx** (le réglage par défaut `proxy_set_header Host $proxy_host;` envoie l'adresse interne, définissez-le donc) :

```
server {
    listen 443 ssl;
    server_name traffic66.example.com;
    ssl_certificate     /etc/ssl/traffic66.crt;
    ssl_certificate_key /etc/ssl/traffic66.key;
    client_max_body_size 200m;
    location / {
        proxy_pass http://127.0.0.1:8066;
        proxy_set_header Host $http_host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
}
```

**Caddy** transmet le nom d'hôte de lui-même et obtient un certificat pour lui :

```
traffic66.example.com {
    reverse_proxy 127.0.0.1:8066
}
```

**Traefik** transmet le nom d'hôte de lui-même (`passHostHeader` est activé par défaut) ; configuration dynamique pour le fournisseur file :

```
http:
  routers:
    traffic66:
      rule: Host(`traffic66.example.com`)
      entryPoints: [websecure]
      tls: {}
      service: traffic66
  services:
    traffic66:
      loadBalancer:
        servers:
          - url: http://127.0.0.1:8066
```

<a id="monitoring"></a>

### Supervision

`/metrics` donne l’état de traffic66 lui-même au format Prometheus : enregistrements reçus, refusés et abandonnés, datagrammes par port de collecte, erreurs d’écriture et occupation du disque. Comme le reste de l’interface web, il demande une connexion ; donnez à Prometheus un utilisateur à lui (`traffic66 passwd -user prometheus`) et son mot de passe :

```
scrape_configs:
  - job_name: traffic66
    scheme: https
    basic_auth:
      username: prometheus
      password: '…'
    static_configs:
      - targets: ['traffic66.example.com']
```

<a id="command-line-help"></a>

### Aide en ligne de commande

`traffic66 help` liste les commandes ; `traffic66 help <command>` ou `traffic66 <command> -h` montre les options d'une commande avec des exemples.

```
traffic66 help
traffic66 help serve
traffic66 help pcap
```
