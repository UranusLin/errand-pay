#!/bin/sh
# Runs once, when the Postgres volume is first initialised (docker-entrypoint-initdb.d).
# POSTGRES_DB (errand) is created by the image; this adds the merchants' shared
# database. Both merchants (Aevum Air and ShadyFly) use it: their rows are keyed
# by merchant address, and each holds a per-merchant advisory lock.
set -eu
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres <<-SQL
	CREATE DATABASE errand_air OWNER "$POSTGRES_USER";
SQL
