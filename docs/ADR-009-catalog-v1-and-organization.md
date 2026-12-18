# ADR-009: Catálogo de modelos catalog/v1, identidad NPUniverseDev y schema v5

**Date:** 2026-12-18
**Status:** Accepted
**Supersedes:** ADR-007 (referencias a repo/dominio y al flujo HF-only)
**Repo:** `github.com/NPUniverseDev/npu-optimize`

## Context

Coexistían tres fuentes de modelos sin contrato común: búsqueda directa en
HuggingFace, un consumo parcial del catálogo propio (descartando
`file_size_mb`, `ram_min_mb` y `file_hash_sha256` y volviendo a pedir
tamaños a HF para cada repo) y el snapshot público de
`NPUniverseDev/model-catalog`. Además el proyecto cambió de propietario
(`Ericson246` → `NPUniverseDev`) sin migrar módulo Go, badges ni `$schema`
(los enlaces `Ericson246.github.io` devolvían 404).

`NPU-Check` ya consume el contrato `catalog/v1` con la cadena
API → snapshot → caché. La decisión es compartir ese contrato en vez de
mantener un cliente divergente.

## Decision

### 1. Fuente de descubrimiento por defecto (`--source auto`)

1. API propia `GET https://catalog.npuniverse.com/v1/catalog` (timeout 15 s).
2. Snapshot: última release de `NPUniverseDev/model-catalog`, verificando
   el asset `.json` contra su `.sha256` (timeout 60 s).
3. Caché local `~/.npu-optimize/cache/model-catalog-v1.json` (fallback offline).
4. HF search — solo en modo `auto`, si 1–3 fallan o no hay candidatos.

`--source catalog` fuerza 1–3 sin fallback silencioso a HF; `--source hf`
conserva el comportamiento anterior. La resolución flag > env/config
(`NPU_OPTIMIZE_SOURCE`, sección `source` del config) > `auto`.

### 2. Uso del payload completo

`catalog/v1` aporta por formato `ram_min_mb`, `file_size_mb`,
`file_hash_sha256`, `is_available`, `auto_approved`, `brand_name` y, por
modelo, `param_count`. El cliente los usa para:

- prefiltro barato por memoria (`ram_min_mb`) y descarte best-fit antes de
  cualquier llamada de red;
- tamaños/SHA por `Sibling`, de modo que `paths-info` de HF solo se consulta
  para finalistas sin datos (máx. 30 descargas de header GGUF);
- popularidad neutral en el scoring cuando la fuente es el catálogo (sin
  datos de descargas; la posición de búsqueda HF sigue siendo la proxy en
  modo `hf`).

`auto_approved`/`trust_reason` son señal de confianza para scoring, nunca
filtro duro (la mayoría de formatos válidos no están auto-aprobados).

### 3. Identidad y versionado

- Módulo Go canónico: `github.com/NPUniverseDev/npu-optimize`. La ruta
  antigua redirige vía GitHub pero no debe usarse en documentación nueva.
- `$schema`/`$id`: `https://npuniversedev.github.io/npu-optimize/schemas/`.
  Se publican `v1.json` y `error-v1.json`, que faltaban.
- Versión del tool: ldflags de GoReleaser o `debug.ReadBuildInfo` en local
  (fallback `0.5.0-dev` en desarrollo). `--llama-bench-version` deriva de
  `constants.LlamaBenchVersion` (única fuente).
- Dos catálogos, nombres separados: *model catalog* (`catalog/v1`, repo
  `model-catalog`) ≠ *runtime catalog* (JSON de llama.cpp en
  `docs/runtime-catalog.json`, embebido en `internal/runtime/`). El sync de
  runtimes escribe ambas copias en el mismo commit y captura el `digest`
  SHA256 de la API de GitHub.

### 4. Schema v5 (línea 0.5.x): `cache_ram` y `no_mmap`

- `inference_params.cache_ram` (#13): MB recomendados de `--cache-ram`
  (0 = desactivar; ausente = default de llama-server). Se calcula desde el
  header GGUF (2 prompts × KV/token, acotado por RAM libre) con fallback
  por RAM total. Se emite también en v3/v4 como extensión opcional y se
  formaliza en `v5.json`; `detect` negocia hasta v5, `benchmark` sigue en v4.
- `backend_params.llama.cpp.no_mmap` (#14): `true` solo con offload
  completo (`n_gpu_layers == -1`), modelo que cabe en VRAM y GPU activa.

## Consequences

- `detect` funciona sin token de HF en modo `auto`/`catalog` y offline con
  caché; el coste es depender de la disponibilidad de `catalog.npuniverse.com`
  (mitigado por snapshot + caché + fallback HF en `auto`).
- El contrato `catalog/v1` queda acoplado a NPU-Check y a
  `ericson-infra/api-model`: cambios de contrato exigen ADR nuevo y
  sincronización entre repos (el payload se valida: `version == 1`,
  formatos no vacíos).
- La migración de módulo es breaking para `go install` con la ruta antigua
  (GitHub redirige los clones, pero el path del módulo debe coincidir con
  el import). Se hace ahora, con uso público aún mínimo.
- `benchmark` permanece en schema v4; v5 solo añade `cache_ram`/`no_mmap`
  ya emitidos como extensión, sin ruptura para consumidores estrictos de v4
  que ignoren campos desconocidos.

## Alternatives Considered

- Solo API, sin snapshot: rechazado; el snapshot versionado y verificado es
  el fallback que ya usa NPU-Check y protege frente a caídas de la API.
- Mantener el módulo `Ericson246`: rechazado; perpetúa `$schema` 404 y
  rutas de instalación incorrectas. El coste de migrar crece con el uso.
- Bump de schema en cada campo nuevo (v6 para `cache_ram`): rechazado para
  0.5.x; la extensión opcional en v3/v4 + formalización en v5 es compatible
  con consumidores que ignoran campos extra.
