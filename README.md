# Geo-Aggregator

Автономный агрегатор GeoIP и GeoSite данных. Объединяет мировые и российские базы в единые текстовые списки по категориям, обновляется ежедневно.

## Использование

Списки и индексы опубликованы по двум адресам с одинаковыми путями: GitHub Pages и raw.githubusercontent.com. Ссылки внутри индекса ведут на тот же адрес, с которого он получен.

Прямая ссылка на категорию (<буква> — первый символ тега в нижнем регистре):
```
https://ground-zerro.github.io/Geo-Aggregator/source/<буква>/<tag>.txt
https://ground-zerro.github.io/Geo-Aggregator/source/y/youtube.txt
https://raw.githubusercontent.com/Ground-Zerro/Geo-Aggregator/main/source/<буква>/<tag>.txt
https://raw.githubusercontent.com/Ground-Zerro/Geo-Aggregator/main/source/y/youtube.txt
```

Индекс всех категорий:
```
https://ground-zerro.github.io/Geo-Aggregator/db/database.json
https://ground-zerro.github.io/Geo-Aggregator/db/database.json.gz
https://raw.githubusercontent.com/Ground-Zerro/Geo-Aggregator/main/db/database.json
https://raw.githubusercontent.com/Ground-Zerro/Geo-Aggregator/main/db/database.json.gz
```

Geo-файлы для v2ray/v2fly (последний релиз и raw):
```
https://github.com/Ground-Zerro/Geo-Aggregator/releases/latest/download/geosite_GA.dat
https://github.com/Ground-Zerro/Geo-Aggregator/releases/latest/download/geoip_GA.dat
https://raw.githubusercontent.com/Ground-Zerro/Geo-Aggregator/main/geodat/geosite_GA.dat
https://raw.githubusercontent.com/Ground-Zerro/Geo-Aggregator/main/geodat/geoip_GA.dat
```

Каталог сервисов — категории и входящие в них теги:
```
https://ground-zerro.github.io/Geo-Aggregator/db/catalog.json
https://ground-zerro.github.io/Geo-Aggregator/db/catalog.json.gz
https://raw.githubusercontent.com/Ground-Zerro/Geo-Aggregator/main/db/catalog.json
https://raw.githubusercontent.com/Ground-Zerro/Geo-Aggregator/main/db/catalog.json.gz
```

19 категорий, 312 сервисов. Состав задаёт `db/catalog.map.yml`; ссылка на список тега собирается из полей `base` и `src`.

> Каталог составляется вручную: категории, названия и иконки не выводятся из данных автоматически. Заметили неточность, неверную категорию или отсутствующий сервис — откройте issue или pull request.

## Источники

| Репозиторий | Данные |
|---|---|
| [Loyalsoldier/v2ray-rules-dat](https://github.com/Loyalsoldier/v2ray-rules-dat) | IP + домены (proxy, gfw, reject и др.) |
| [v2fly/geoip](https://github.com/v2fly/geoip) | IP-диапазоны по странам и сервисам |
| [v2fly/domain-list-community](https://github.com/v2fly/domain-list-community) | Домены (1400+ тегов) |
| [runetfreedom/russia-v2ray-rules-dat](https://github.com/runetfreedom/russia-v2ray-rules-dat) | IP + домены РФ (заблокированные) |
| [itdoginfo/allow-domains](https://github.com/itdoginfo/allow-domains) | Домены РФ (inside/outside) |
| [antifilter.download](https://antifilter.download) | IP-адреса + домены (АнтиФильтр) |
| [DanielLavrushin/b4geoip](https://github.com/DanielLavrushin/b4geoip) | IP-диапазоны (расширенная база RUNETFREEDOM) |

---

*Автоматически сгенерировано GitHub Actions · 1766 категорий · 2026-12-11 19:00 UTC*
