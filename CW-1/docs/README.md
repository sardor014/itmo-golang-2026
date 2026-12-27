# Swagger UI

[Инструкция по запуску](../README.md) описывает настройку сервиса и PostgreSQL. После запуска откройте [Swagger UI](http://localhost:18080/docs). Для просмотра без сервера достаточно открыть [swagger.html](swagger.html) в браузере. В этом режиме отправка запросов отключена.

После изменения [шаблона OpenAPI](openapi.yaml.tmpl), [шаблона страницы](swagger.html.tmpl) или списка статусов выполните `make swagger` из каталога `CW-1`. Команда обновит `openapi.yaml` и `swagger.html`.
