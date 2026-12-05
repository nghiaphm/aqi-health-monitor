<#
.SYNOPSIS
  S10-T04 Database Backup/Restore & Controlled Migration Rollback Verification Script.
  Runs strictly against isolated scratch databases on Docker aqi-postgres and drops them in finally.
#>
$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
$envFile = Join-Path $repoRoot ".env"
$migrationsHostDir = Join-Path $repoRoot "backend\migrations"
$dockerNetwork = "aqi-health-monitor_aqi-network"

$envMap = @{}
Get-Content $envFile | ForEach-Object {
    if ($_ -match '^([A-Z0-9_]+)=(.*)$') {
        $envMap[$matches[1]] = $matches[2].Trim()
    }
}
$dbUser = $envMap['DB_USER']
$dbPass = $envMap['DB_PASSWORD']

$srcDb = "aqi_s10_bak_src"
$dstDb = "aqi_s10_bak_dst"
$dumpInContainer = "/tmp/aqi_s10_backup.sql"

$srcDsn = "postgres://${dbUser}:${dbPass}@postgres:5432/${srcDb}?sslmode=disable"
$dstDsn = "postgres://${dbUser}:${dbPass}@postgres:5432/${dstDb}?sslmode=disable"

function Invoke-DockerMigrate {
    param([string]$Dsn, [string[]]$MigrateArgs)
    docker run --rm --network $dockerNetwork -v "${migrationsHostDir}:/migrations:ro" migrate/migrate:v4.18.1 -path=/migrations -database $Dsn @MigrateArgs
    if ($LASTEXITCODE -ne 0) { throw "docker migrate failed ($($MigrateArgs -join ' '))" }
}

Push-Location $repoRoot
try {
    Write-Host "[1/6] Creating isolated scratch DBs '$srcDb' and '$dstDb'..."
    @"
DROP DATABASE IF EXISTS $srcDb WITH (FORCE);
DROP DATABASE IF EXISTS $dstDb WITH (FORCE);
CREATE DATABASE $srcDb;
CREATE DATABASE $dstDb;
"@ | docker exec -i aqi-postgres sh -c 'psql -U "$POSTGRES_USER" -d postgres -v ON_ERROR_STOP=1' | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "create scratch DBs failed" }

    Write-Host "[2/6] Applying 12 migrations to '$srcDb' and seeding verification data..."
    Invoke-DockerMigrate -Dsn $srcDsn -MigrateArgs @("up")

    @"
INSERT INTO users (keycloak_id, email, full_name)
VALUES ('user_s10_recovery', 'recovery@example.com', 'S10 Recovery Tester');

INSERT INTO stations (waqi_station_id, name, geom, city, is_active, last_synced_at)
VALUES ('s10bak01', 'Trạm Phục Hồi S10', ST_SetSRID(ST_MakePoint(105.8545, 21.0290), 4326)::geography, 'hanoi', true, NOW());

INSERT INTO aqi_readings (time, station_id, aqi, pm25, dominant_pollutant)
SELECT NOW() - INTERVAL '15 minutes', id, 132, 51.4, 'pm25' FROM stations WHERE waqi_station_id = 's10bak01';
"@ | docker exec -i aqi-postgres sh -c "psql -U `"`$POSTGRES_USER`" -d $srcDb -v ON_ERROR_STOP=1" | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "seed srcDb failed" }

    Write-Host "[3/6] Dumping '$srcDb' with pg_dump..."
    docker exec aqi-postgres sh -c "pg_dump -U `"`$POSTGRES_USER`" -d $srcDb --no-owner --no-privileges -f $dumpInContainer"
    if ($LASTEXITCODE -ne 0) { throw "pg_dump failed" }

    Write-Host "[4/6] Restoring dump into '$dstDb' (TimescaleDB pre/post restore hooks)..."
    @"
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS postgis;
CREATE EXTENSION IF NOT EXISTS timescaledb;
SELECT timescaledb_pre_restore();
"@ | docker exec -i aqi-postgres sh -c "psql -U `"`$POSTGRES_USER`" -d $dstDb -v ON_ERROR_STOP=1" | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "pre-restore setup failed" }

    docker exec aqi-postgres sh -c "psql -U `"`$POSTGRES_USER`" -d $dstDb -f $dumpInContainer" | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "psql restore failed" }

    "SELECT timescaledb_post_restore();" | docker exec -i aqi-postgres sh -c "psql -U `"`$POSTGRES_USER`" -d $dstDb -v ON_ERROR_STOP=1" | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "post-restore failed" }

    Write-Host "[5/6] Verifying restored data integrity (users, PostGIS station, TimescaleDB reading)..."
    $verifySQL = @"
DO `$`$
DECLARE
    u_cnt INT;
    s_cnt INT;
    r_cnt INT;
    near_cnt INT;
BEGIN
    SELECT COUNT(*) INTO u_cnt FROM users WHERE keycloak_id = 'user_s10_recovery';
    SELECT COUNT(*) INTO s_cnt FROM stations WHERE waqi_station_id = 's10bak01';
    SELECT COUNT(*) INTO r_cnt FROM aqi_readings WHERE aqi = 132;
    SELECT COUNT(*) INTO near_cnt FROM stations
      WHERE ST_DWithin(geom, ST_SetSRID(ST_MakePoint(105.8544, 21.0285), 4326)::geography, 20000);
    IF u_cnt <> 1 OR s_cnt <> 1 OR r_cnt <> 1 OR near_cnt <> 1 THEN
        RAISE EXCEPTION 'Restore verification failed: u=%, s=%, r=%, near=%', u_cnt, s_cnt, r_cnt, near_cnt;
    END IF;
    RAISE NOTICE 'RESTORE_DATA_VERIFIED: users=%, stations=%, readings=%, postgis_within_20km=%', u_cnt, s_cnt, r_cnt, near_cnt;
END `$`$;
"@
    $verifySQL | docker exec -i aqi-postgres sh -c "psql -U `"`$POSTGRES_USER`" -d $dstDb -v ON_ERROR_STOP=1"
    if ($LASTEXITCODE -ne 0) { throw "restore data verification failed" }

    Write-Host "[6/6] Verifying controlled migration rollback (down 2 -> up) on '$dstDb'..."
    Invoke-DockerMigrate -Dsn $dstDsn -MigrateArgs @("down", "2")
    Invoke-DockerMigrate -Dsn $dstDsn -MigrateArgs @("up")

    Write-Host "S10_T04_DB_RECOVERY_PASS"
} finally {
    Pop-Location
    docker exec aqi-postgres sh -c "rm -f $dumpInContainer" 2>$null | Out-Null
    @"
DROP DATABASE IF EXISTS $srcDb WITH (FORCE);
DROP DATABASE IF EXISTS $dstDb WITH (FORCE);
"@ | docker exec -i aqi-postgres sh -c 'psql -U "$POSTGRES_USER" -d postgres' 2>$null | Out-Null
}
