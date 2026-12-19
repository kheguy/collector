# go-musthave-metrics-tpl

Шаблон репозитория для трека «Сервер сбора метрик и алертинга».

## Начало работы

1. Склонируйте репозиторий в любую подходящую директорию на вашем компьютере.
2. В корне репозитория выполните команду `go mod init <name>` (где `<name>` — адрес вашего репозитория на GitHub без префикса `https://`) для создания модуля.

## Обновление шаблона

Чтобы иметь возможность получать обновления автотестов и других частей шаблона, выполните команду:

```
git remote add -m v2 template https://github.com/Yandex-Practicum/go-musthave-metrics-tpl.git
```

Для обновления кода автотестов выполните команду:

```
git fetch template && git checkout template/v2 .github
```

Затем добавьте полученные изменения в свой репозиторий.

## Запуск автотестов

Для успешного запуска автотестов называйте ветки `iter<number>`, где `<number>` — порядковый номер инкремента. Например, в ветке с названием `iter4` запустятся автотесты для инкрементов с первого по четвёртый.

При мёрже ветки с инкрементом в основную ветку `main` будут запускаться все автотесты.

Подробнее про локальный и автоматический запуск читайте в [README автотестов](https://github.com/Yandex-Practicum/go-autotests).

## Сборка

Версию, дату и коммит можно передать при сборке через -ldflags

```bash
build_flags="-X main.buildVersion=v1.0.0 -X main.buildDate=$(date -u +%Y-%m-%dT%H:%M:%SZ) -X main.buildCommit=$(git rev-parse --short HEAD)"
go build -ldflags "$build_flags" -o cmd/server/server ./cmd/server
go build -ldflags "$build_flags" -o cmd/agent/agent ./cmd/agent
```

При запуске сервер и агент выводят эти значения, без флагов будет not available

## RSA-ключи (PEM)

Можно сгенерить так:

```bash
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out private.pem
openssl pkey -in private.pem -pubout -out public.pem
```

Сервер получает `-crypto-key=private.pem`, агент `-crypto-key=public.pem`, вместо флага можно использовать `CRYPTO_KEY`

## Структура проекта

Приведённая в этом репозитории структура проекта является рекомендуемой, но не обязательной.

Это лишь пример организации кода, который поможет вам в реализации сервиса.

При необходимости можно вносить изменения в структуру проекта, использовать любые библиотеки и предпочитаемые структурные паттерны организации кода приложения, например:
- **DDD** (Domain-Driven Design)
- **Clean Architecture**
- **Hexagonal Architecture**
- **Layered Architecture**

## Bench

В базовом профиле большая часть аллокаций приходилась на создание gzip.Writer при отправке метрик и сжатии ответа сервера. Теперь компрессоры переиспользуются через общий пул, в SetBatch убран временный срез, GetAll сразу выделяет карту нужного размера. При одинаковой нагрузке из 1k отправок суммарный объём аллокаций уменьшился с 1608.83 до 63.05, это где-то 95%

```text
File: agent.test
Type: alloc_space
Time: Nov 27, 2026 at 2:08am (PST)
Showing nodes accounting for -1567243.48kB, 95.13% of 1647438.22kB total
Dropped 100 nodes (cum <= 8237.19kB)
      flat  flat%   sum%        cum   cum%
-1295352kB 78.63% 78.63% -1574962.12kB 95.60%  compress/flate.NewWriter (inline)
 -271864kB 16.50% 95.13%  -271864kB 16.50%  compress/flate.(*compressor).initDeflate (inline)
  -46.88kB 0.0028% 95.13% -795640.62kB 48.30%  github.com/kheguy/collector/internal/agent.compress
   15.62kB 0.00095% 95.13% -788716.09kB 47.88%  github.com/kheguy/collector/internal/agent.BenchmarkAgent_Report.WithGzip.func1
    3.75kB 0.00023% 95.13% -788759.06kB 47.88%  github.com/kheguy/collector/internal/agent.(*RetryClient).Do
    0.02kB 9.5e-07% 95.13% -1582871.37kB 96.08%  github.com/kheguy/collector/internal/agent.(*Agent).sendMetricsBatch
         0     0% 95.13% -279610.12kB 16.97%  compress/flate.(*compressor).init
         0     0% 95.13% -794618.25kB 48.23%  compress/gzip.(*Writer).Close
         0     0% 95.13% -1574962.12kB 95.60%  compress/gzip.(*Writer).Write
         0     0% 95.13% -788762.81kB 47.88%  github.com/kheguy/collector/internal/agent.(*RetryClient).Do.func1
         0     0% 95.13% -1582871.32kB 96.08%  github.com/kheguy/collector/internal/agent.BenchmarkAgent_Report
         0     0% 95.13% -788762.81kB 47.88%  github.com/kheguy/collector/internal/agent.benchmarkReportClient.Do
         0     0% 95.13% -788762.81kB 47.88%  github.com/kheguy/collector/internal/agent.sendRequest (inline)
         0     0% 95.13% -787874.87kB 47.82%  github.com/kheguy/collector/internal/middlewares.(*gzipResponseWriter).Close
         0     0% 95.13% -788762.81kB 47.88%  github.com/kheguy/collector/internal/retry.Do
         0     0% 95.13% -788762.81kB 47.88%  github.com/kheguy/collector/internal/retry.do
         0     0% 95.13% -788716.09kB 47.88%  net/http.HandlerFunc.ServeHTTP
         0     0% 95.13% -1582871.32kB 96.08%  testing.(*B).run1.func1
         0     0% 95.13% -1582871.32kB 96.08%  testing.(*B).runN
```
