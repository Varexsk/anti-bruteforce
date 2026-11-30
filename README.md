# Anti-bruteforce

[![CI](https://github.com/Varexsk/anti-bruteforce/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/Varexsk/anti-bruteforce/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/varexsk/anti-bruteforce)](https://goreportcard.com/report/github.com/varexsk/anti-bruteforce)

Сервис защиты от подбора паролей. Проектная работа курса OTUS "Golang Developer".

Перед входом пользователя другой сервис спрашивает у него: пускать или нет.
Сервис получает логин, пароль и IP и отвечает `ok=true` или `ok=false`.

Как он решает:

- IP в белом списке: пускаем;
- IP в чёрном списке: не пускаем;
- иначе проверяем лимиты: не больше 10 попыток в минуту на логин,
  100 на пароль и 1000 на IP. Лимиты можно поменять в `configs/config.yaml`.

## Запуск

Нужны Docker, make и Go 1.25.

```bash
make run
```

В первый раз команда создаст файл `.env` и попросит пароль для базы.
Впиши его в `.env` (только буквы и цифры) и запусти `make run` ещё раз.

Сервис работает на `localhost:50051`. Остановить: `make down`.

Другие команды:

```bash
make build              # собрать сервис и CLI в папку bin
make test               # юнит-тесты
make test-integration   # интеграционные тесты (в Docker)
make lint               # линтер
```

## CLI

```bash
./bin/abf-cli blacklist add 192.1.1.0/25
./bin/abf-cli blacklist remove 192.1.1.0/25
./bin/abf-cli whitelist add 10.0.0.1
./bin/abf-cli whitelist remove 10.0.0.1
./bin/abf-cli reset -login admin -ip 10.0.0.1
./bin/abf-cli help
```

## Решения

Согласовано с ментором:

- белый список важнее чёрного;
- `192.1.1.5/25` сохраняется как `192.1.1.0/25`;
- из списка удаляется только точно такая же сеть;
- лимит восстанавливается постепенно, а не раз в минуту;
- если попытку не пустили по одному лимиту, другие лимиты она не тратит;
- `reset` не сбрасывает лимит пароля;
- пароль в памяти хранится как sha256;
- лимиты хранятся в памяти, списки в PostgreSQL.
