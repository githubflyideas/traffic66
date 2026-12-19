[English](../README.md) | [中文](README.zh.md) | [हिन्दी](README.hi.md) | [Español](README.es.md) | [العربية](README.ar.md) | [Français](README.fr.md) | [বাংলা](README.bn.md) | [Português](README.pt.md) | [Bahasa Indonesia](README.id.md) | [اردو](README.ur.md) | **Русский** | [Deutsch](README.de.md) | [日本語](README.ja.md) | [Tiếng Việt](README.vi.md) | [한국어](README.ko.md) | [繁體中文](README.zh-tw.md)

# traffic66 — коллектор и анализатор трафика NetFlow, sFlow и IPFIX

**▶ [Онлайн-демо (только чтение, примерные данные)](https://githubflyideas.github.io/traffic66/demo/)**

Анализ потоков sFlow, NetFlow и IPFIX в одной программе: кто занимает
полосу, куда уходит трафик и сходятся ли цифры с собственными счётчиками
интерфейсов устройств — в веб-интерфейсе и в терминальном интерфейсе.

Данные о трафике остаются на вашем сервере: никакой телеметрии, ничего никуда не выгружается.

Одна программа, больше ничего ставить не надо: без сервера базы данных, без Docker. Работает на маленькой машине. Сборки x86-64 работают на любом 64-битном процессоре x86, включая старые виртуальные машины; каждый выпуск перед публикацией проверяется на эмулированном базовом процессоре.

Веб-интерфейс и терминальный интерфейс на 16 языках.

- **Оповещения о трафике (Enterprise, MSP):** почта и webhook (JSON, WeCom, DingTalk, Feishu или Slack), когда один из самых загруженных адресов резко растёт или падает.
- **Отчёты по расписанию (Enterprise, MSP):** отчёт за предыдущий день, неделю или месяц на почту, в выбранный час.
- **Резервное копирование в S3:** traffic66 копирует себя в Amazon S3 или S3-совместимое хранилище, не останавливаясь; с заданной парольной фразой каждая копия шифруется, прежде чем покинуть эту машину.

## Быстрый старт

1. Скачайте архив для своей системы: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. Распакуйте и запустите программу:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: распакуйте `traffic66-windows-amd64.zip` и запустите `traffic66.exe` (можно двойным щелчком).

macOS: сначала выполните в папке `xattr -dr com.apple.quarantine .`.

Скачайте `SHA256SUMS` в ту же папку, что и архив, и проверьте: `sha256sum -c SHA256SUMS --ignore-missing`; обновление, откат и обратный прокси — в [руководстве](MANUAL.ru.md#12-install-upgrade-reverse-proxy-monitoring).

Затем:

- Веб-интерфейс: `https://<IP сервера>:8066`. Слушает на всех сетевых интерфейсах.
- Вход: пользователь `admin`, пароль `traffic66`. При первом входе нужно задать новый пароль.
- Направьте устройства на IP сервера: sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739 (все интерфейсы; каждый порт принимает любой протокол).
- Сразу после запуска данных может не быть — это нормально: устройство появляется в **Настройки** через несколько секунд после первого пакета, графики отстают примерно на минуту. NetFlow v9/IPFIX сначала нужен шаблон устройства; записи устройства, которое ещё не сообщило частоту выборки, удерживаются до 5 минут (`-sampling-wait`), затем считаются как 1:1.
- Требования: ничего устанавливать не нужно. Не открывайте веб-интерфейс напрямую в интернет: используйте его во внутренней сети или за обратным прокси с HTTPS. HTTPS можно включить и на самой странице (Настройки → Сертификат SSL): самоподписанные и загруженные сертификаты бесплатны; автоматические сертификаты Let's Encrypt — функция регистрации, и для них домен должен указывать на этот сервер, а порты 80 и 443 — до него доходить. Новая установка запускается с HTTPS и самоподписанным сертификатом; на открытый HTTP переключаются в Настройки → SSL-сертификат, а флаг `-http` заставляет этот запуск работать по открытому HTTP. Существующая установка при обновлении сохраняет текущий режим. Браузер предупредит о самоподписанном сертификате; просто продолжите.

## Направьте устройства сюда

Замените 192.168.1.10 на адрес машины, где работает traffic66. Выборка 1:1000 — хорошее начало на гигабитных линках; на маленьком линке или фаерволе отправляйте без выборки, если устройство позволяет. Это примеры из документации каждого производителя; сверьте со своей версией прошивки.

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

**pfSense**: установите пакет softflowd и в **Services > softflowd** выберите интерфейс, хост 192.168.1.10, порт 2055, версию 9. В pfSense Plus есть также **Firewall > Packet Flow Data (pflow)**.

**OPNsense**: в **Reporting > NetFlow** выберите интерфейсы, версию 9, назначение 192.168.1.10:2055 и нажмите Apply.

## Частые команды

Для обычной работы параметры не нужны: просто запустите `./traffic66`. Варианты ниже — только для особых случаев.

- `./traffic66`  
  Запуск с настройками по умолчанию.

- `./traffic66 -addr :9000`  
  Веб-интерфейс на порту 9000 вместо 8066.

- `./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739`  
  Сменить порты коллекторов (здесь NetFlow на 9995).

- `./traffic66 -addr 192.168.1.10:8066 -listen sflow=192.168.1.10:6343,netflow=192.168.1.10:2055,ipfix=192.168.1.10:4739`  
  Слушать только на одном IP-адресе вместо всех интерфейсов.

- `./traffic66 -data /var/lib/traffic66`  
  Хранить данные в другом каталоге (по умолчанию `traffic66-data` рядом с программой).
- `./traffic66 -min-free auto`  
  Держать свободное место на диске данных; сначала удаляются самые старые детали потоков, сводки остаются (`0` отключает).

- `./traffic66 passwd`  
  Задать или сбросить пароль admin (с `-data DIR`, если используется).

- `traffic66.exe interfaces`  
  Windows: список сетевых карт (имя и номер).

- `traffic66.exe -capture Wi-Fi`  
  Windows: анализ трафика самого ПК на этой карте (имя или номер). Нужен Npcap (npcap.com).

- `./traffic66 interfaces`  
  Linux, macOS: список сетевых карт.

- `sudo ./traffic66 -capture eth0`  
  Linux: анализ трафика этой машины на eth0 (macOS: `-capture en0`).

- `./traffic66 tui`  
  Терминальный интерфейс на машине traffic66.

- `TRAFFIC66_PASSWORD='your-password' ./traffic66 tui -server http://192.168.1.10:8066 -user admin`  
  Терминальный интерфейс к удалённому traffic66.

- `./traffic66 demo`  
  Попробовать с имитацией устройств. При первом запуске сначала создаётся сутки имитированной истории и тот же день прошлой недели (несколько секунд, на медленных дисках дольше), затем открывается веб-интерфейс.

- `./traffic66 backup`  
  Резервная копия каталога данных (сначала остановите traffic66; снимок с проверкой).

- `./traffic66 -s3-bucket BUCKET -s3-every 24h`  
  Резервное копирование в S3 на ходу (см. руководство; `TRAFFIC66_S3_PASSPHRASE` шифрует).

- `./traffic66 restore ФАЙЛ`  
  Восстановить снимок (`-check ФАЙЛ` только проверяет). Добавляйте `-data КАТАЛОГ` только при нестандартном каталоге данных.

## Скриншоты

<img src="images/overview.png" alt="Обзор" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/billing.png" alt="Биллинг" width="100%">

<img src="images/geo.png" alt="География и сети" width="49%"> <img src="images/interfaces.png" alt="Сверка интерфейсов" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

<img src="images/paths.png" alt="Пути потоков" width="49%"> <img src="images/findings.png" alt="Находки" width="49%">

## Полное руководство

В веб-интерфейсе: **Справка** в меню. На GitHub: [MANUAL.ru.md](MANUAL.ru.md)

16 языков. Бесплатно для некоммерческого использования; компания может оценивать продукт менее 32 дней, затем нужна коммерческая лицензия ([лицензия](../LICENSING.md)).

- **Бесплатно**: некоммерческое использование (личное, школы, благотворительные организации, наука, госучреждения) и оценка компанией в течение менее 32 дней. Для любого другого использования нужна коммерческая лицензия. Подробности: [LICENSING.md](../LICENSING.md).

| | Бесплатно | Standard | Enterprise | MSP |
|---|---|---|---|---|
| Сбор потоков, Обзор, TOP, детали трафика, записи потоков, пути потоков, География и сети, данные об угрозах, офлайн pcap | ✓ | ✓ | ✓ | ✓ |
| Резервное копирование в S3 на ходу (по желанию с шифрованием, прежде чем покинуть эту машину) | ✓ | ✓ | ✓ | ✓ |
| Учётные записи | 3 | 10 | без ограничений | без ограничений |
| Отчёты и страницы | отметка «traffic66 НЕ ЗАРЕГИСТРИРОВАНО» | без отметки | без отметки | без отметки |
| Рабочее использование компанией | – (только оценка, менее 32 дней) | ✓ | ✓ | ✓ |
| Обнаружения, Биллинг (по продуктовой линии, биллинговому пулу, группе IP или одному IP; цены 95-го процентиля и объёма с суммами; экспорт, месячные счета), Сверка интерфейсов, Инвентарь | – | – | ✓ | ✓ |
| Биллинг клиентов (клиенты, договоры, зафиксированные счета) и стоимость аплинка (поставщики, каналы, договоры затрат, маржа, счета поставщиков) | – | – | ✓ | ✓ |
| Учётные записи только для чтения, встраиваемые графики, свой логотип | – | – | ✓ | ✓ |
| Вход через LDAP / Active Directory, syslog в SIEM | – | – | ✓ | ✓ |
| Оповещения о трафике по почте и через webhook, отчёт по расписанию на почту | – | – | ✓ | ✓ |
| White label (ваше название продукта) | – | – | – | ✓ |
| Цена | бесплатно | по запросу | по запросу | по запросу |

Подписка или бессрочная лицензия. Чтобы купить, отправьте номер установки из нижней части любой страницы на route66traffic66@gmail.com.
