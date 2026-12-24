[English](../README.md) | [中文](README.zh.md) | [हिन्दी](README.hi.md) | [Español](README.es.md) | [العربية](README.ar.md) | **Français** | [বাংলা](README.bn.md) | [Português](README.pt.md) | [Bahasa Indonesia](README.id.md) | [اردو](README.ur.md) | [Русский](README.ru.md) | [Deutsch](README.de.md) | [日本語](README.ja.md) | [Tiếng Việt](README.vi.md) | [한국어](README.ko.md) | [繁體中文](README.zh-tw.md)

# traffic66 — collecteur et analyseur de trafic NetFlow, sFlow et IPFIX

**▶ [Démo en ligne (lecture seule, données d’exemple)](https://githubflyideas.github.io/traffic66/demo/)**

Analyse de flux sFlow, NetFlow et IPFIX en un seul programme : qui consomme
la bande passante, où va le trafic et si les chiffres concordent avec les
compteurs d'interface des équipements eux-mêmes, dans une interface web et
dans une interface terminal.

Vos données de trafic restent sur votre propre serveur : aucune télémétrie, rien n’est envoyé nulle part.

Un seul programme, rien d'autre à installer : pas de serveur de base de données, pas de Docker. Il tourne sur une petite machine. Les versions x86-64 tournent sur tout CPU x86 64 bits, y compris les anciennes machines virtuelles ; chaque version est vérifiée sur un CPU de base émulé avant publication.

Interface web et terminal en 16 langues.

- **Alertes de trafic (Enterprise, MSP) :** e-mail et webhook (JSON, WeCom, DingTalk, Feishu ou Slack) quand une des adresses les plus chargées monte ou chute brutalement.
- **Rapports programmés (Enterprise, MSP) :** le rapport de la veille, de la semaine ou du mois précédent par e-mail, à une heure choisie.
- **Sauvegarde vers S3 :** traffic66 se sauvegarde vers Amazon S3 ou un stockage compatible S3 sans s'arrêter ; avec une phrase de passe, chaque sauvegarde est chiffrée avant de quitter cette machine.

## Démarrage rapide

1. Téléchargez l'archive de votre système : [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. Décompressez-la et lancez le programme :

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows : décompressez `traffic66-windows-amd64.zip` et lancez `traffic66.exe` (un double-clic suffit).

macOS : lancez d'abord `xattr -dr com.apple.quarantine .` dans le dossier.

Téléchargez `SHA256SUMS` dans le même dossier que l'archive, puis vérifiez : `sha256sum -c SHA256SUMS --ignore-missing` ; mise à jour, retour arrière et proxy inverse dans le [manuel](MANUAL.fr.md#12-install-upgrade-reverse-proxy-monitoring).

Ensuite :

- Interface web : `https://<IP du serveur>:8066`. Elle écoute sur toutes les interfaces réseau.
- Connexion : utilisateur `admin`, mot de passe `traffic66`. La première connexion impose un nouveau mot de passe.
- Faites envoyer vos équipements vers l'IP du serveur : sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739 (toutes les interfaces ; chaque port accepte tous les protocoles).
- Juste après le démarrage, il est normal de ne rien voir un instant : un équipement apparaît dans **Paramètres** quelques secondes après son premier paquet, et les graphiques suivent avec environ une minute de retard. NetFlow v9/IPFIX ont d'abord besoin du modèle (template) de l'équipement ; les enregistrements d'un équipement qui n'a pas encore envoyé son taux d'échantillonnage sont conservés jusqu'à 5 minutes (`-sampling-wait`), puis comptés en 1:1.
- Configuration requise : rien à installer. N'exposez pas l'interface web directement sur Internet : gardez-la sur le réseau interne ou derrière un proxy inverse en HTTPS. HTTPS peut aussi s'activer dans la page même (Réglages → Certificat SSL) : les certificats auto-signés et téléversés sont gratuits ; les certificats automatiques Let's Encrypt sont une fonction d'enregistrement et exigent que le domaine pointe vers ce serveur et que les ports 80 et 443 l'atteignent. Une nouvelle installation démarre en HTTPS avec un certificat auto-signé ; passez au HTTP en clair dans Paramètres → Certificat SSL, ou démarrez avec `-http` pour forcer le clair pour ce lancement. Une installation existante garde son mode actuel lors d'une mise à jour. Le navigateur avertira au sujet du certificat auto-signé ; continuez quand même.

## Pointez vos équipements ici

Remplacez 192.168.1.10 par l'adresse de la machine qui exécute traffic66. Un échantillonnage 1:1000 est un bon début sur les liens gigabit ; sur un petit lien ou un pare-feu, envoyez sans échantillonnage si l'équipement le permet. Ce sont des exemples tirés de la documentation de chaque fabricant ; vérifiez-les par rapport à votre version de firmware.

**VyOS** (sFlow, UDP 6343)

```
set system sflow interface eth0
set system sflow sampling-rate 1000
set system sflow polling 30
set system sflow server 192.168.1.10 port 6343
commit
```

**MikroTik RouterOS** (NetFlow v9, UDP 2055)

```
/ip traffic-flow set enabled=yes interfaces=all active-flow-timeout=1m inactive-flow-timeout=15s
/ip traffic-flow target add dst-address=192.168.1.10 port=2055 version=9 v9-template-timeout=1m
```

**Cisco IOS / IOS XE** (NetFlow v9, UDP 2055)

```
flow record TRAFFIC66
 match ipv4 source address
 match ipv4 destination address
 match transport source-port
 match transport destination-port
 match ip protocol
 match interface input
 collect counter bytes long
 collect counter packets long
 collect timestamp sys-uptime first
 collect timestamp sys-uptime last
flow exporter TRAFFIC66
 destination 192.168.1.10
 transport udp 2055
 template data timeout 60
flow monitor TRAFFIC66
 record TRAFFIC66
 exporter TRAFFIC66
 cache timeout active 60
 cache timeout inactive 15
interface GigabitEthernet0/1
 ip flow monitor TRAFFIC66 input
```

**FortiGate** (NetFlow v9, UDP 2055; FortiOS 7.2 and later)

```
config system netflow
    set active-flow-timeout 60
    set inactive-flow-timeout 15
    set template-tx-timeout 60
    config collectors
        edit 1
            set collector-ip 192.168.1.10
            set collector-port 2055
        next
    end
end
config system interface
    edit "wan1"
        set netflow-sampler both
    next
end
```

**pfSense** : installez le paquet softflowd, puis dans **Services > softflowd** choisissez l'interface, hôte 192.168.1.10, port 2055, version 9. Sur pfSense Plus, il y a aussi **Firewall > Packet Flow Data (pflow)**.

**OPNsense** : dans **Reporting > NetFlow**, choisissez les interfaces, version 9, destination 192.168.1.10:2055, puis Apply.

## Commandes courantes

L'usage normal ne demande aucun paramètre : lancez simplement `./traffic66`. Les options ci-dessous ne servent qu'aux cas particuliers.

- `./traffic66`  
  Démarrer avec les valeurs par défaut ci-dessus.

- `./traffic66 -addr :9000`  
  Interface web sur le port 9000 au lieu de 8066.

- `./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739`  
  Changer les ports des collecteurs (ici NetFlow sur 9995).

- `./traffic66 -addr 192.168.1.10:8066 -listen sflow=192.168.1.10:6343,netflow=192.168.1.10:2055,ipfix=192.168.1.10:4739`  
  Écouter sur une seule adresse IP au lieu de toutes les interfaces.

- `./traffic66 -data /var/lib/traffic66`  
  Garder les données dans un autre répertoire (par défaut : `traffic66-data` à côté du programme).
- `./traffic66 -min-free auto`  
  Garder de l'espace libre sur le disque de données ; le détail des flux le plus ancien part d'abord, les résumés restent (`0` désactive).

- `./traffic66 passwd`  
  Définir ou réinitialiser le mot de passe admin (ajoutez `-data DIR` si vous en utilisez un).

- `traffic66.exe interfaces`  
  Windows : lister les cartes réseau (nom et numéro).

- `traffic66.exe -capture Wi-Fi`  
  Windows : analyser le trafic de ce PC sur cette carte (nom ou numéro). Nécessite Npcap (npcap.com).

- `./traffic66 interfaces`  
  Linux, macOS : lister les cartes réseau.

- `sudo ./traffic66 -capture eth0`  
  Linux : analyser le trafic de cette machine sur eth0 (macOS : `-capture en0`).

- `./traffic66 tui`  
  Interface terminal sur la machine traffic66.

- `TRAFFIC66_PASSWORD='your-password' ./traffic66 tui -server http://192.168.1.10:8066 -user admin`  
  Interface terminal connectée à un traffic66 distant.

- `./traffic66 demo`  
  Essayer avec des équipements simulés. Le premier démarrage génère d'abord une journée d'historique simulé et le même jour de la semaine précédente (quelques secondes, plus sur un disque lent), puis ouvre l'interface web.

- `./traffic66 backup`  
  Sauvegarder le répertoire de données (arrêtez traffic66 avant ; sauvegarde vérifiée).

- `./traffic66 -s3-bucket BUCKET -s3-every 24h`  
  Sauvegarde vers S3 en fonctionnement (voir le manuel ; `TRAFFIC66_S3_PASSPHRASE` chiffre).

- `./traffic66 restore FICHIER`  
  Restaurer une sauvegarde (`-check FICHIER` vérifie seulement). Ajoutez `-data RÉPERTOIRE` seulement avec un répertoire de données personnalisé.

## Captures d'écran

<img src="images/overview.png" alt="Vue d'ensemble" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/billing.png" alt="Facturation" width="100%">

<img src="images/geo.png" alt="Géographie et réseaux" width="49%"> <img src="images/interfaces.png" alt="Contrôle des interfaces" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

<img src="images/paths.png" alt="Chemins de flux" width="49%"> <img src="images/findings.png" alt="Constats" width="49%">

## Manuel complet

Dans l'interface web : **Aide** dans le menu. Sur GitHub : [MANUAL.fr.md](MANUAL.fr.md)

16 langues. Gratuit pour un usage non commercial ; une entreprise peut l'évaluer moins de 32 jours, puis il lui faut une licence commerciale ([licence](../LICENSING.md)).

- **Gratuit** : usage non commercial (personnel, établissements d'enseignement, associations, recherche, administrations) et évaluation par une entreprise pendant moins de 32 jours. Tout autre usage nécessite une licence commerciale. Détails : [LICENSING.md](../LICENSING.md).

| | Gratuit | Standard | Enterprise | MSP |
|---|---|---|---|---|
| Collecte des flux, Vue d'ensemble, TOP, détails du trafic, enregistrements de flux, chemins de flux, Géo et réseaux, renseignement sur les menaces, pcap hors ligne | ✓ | ✓ | ✓ | ✓ |
| Sauvegarde vers S3 en fonctionnement (chiffrement facultatif avant de quitter cette machine) | ✓ | ✓ | ✓ | ✓ |
| Comptes | 3 | 10 | illimités | illimités |
| Rapports et pages | mention « traffic66 NON ENREGISTRÉ » | sans mention | sans mention | sans mention |
| Utilisation en production par une entreprise | – (évaluation uniquement, moins de 32 jours) | ✓ | ✓ | ✓ |
| Détections, Facturation (par ligne de produit, pool de facturation, groupe IP ou IP unique ; tarification au 95e percentile et au volume avec montants ; export, relevés mensuels), Vérification des interfaces, Inventaire | – | – | ✓ | ✓ |
| Facturation client (clients, contrats, factures figées) et coût amont (fournisseurs, liens, contrats de coût, marge, relevés fournisseurs) | – | – | ✓ | ✓ |
| Comptes en lecture seule, graphiques intégrés, votre propre logo | – | – | ✓ | ✓ |
| Connexion LDAP / Active Directory, syslog vers un SIEM | – | – | ✓ | ✓ |
| Alertes de trafic par e-mail et webhook, rapport programmé par e-mail | – | – | ✓ | ✓ |
| Marque blanche (votre propre nom de produit) | – | – | – | ✓ |
| Prix | gratuit | sur demande | sur demande | sur demande |

Licence par abonnement ou perpétuelle. Pour acheter, envoyez le numéro d'installation affiché en bas de chaque page à route66traffic66@gmail.com.
