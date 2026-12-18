# Roadmap — npu-optimize

Documento vivo. Los ADRs en `docs/` registran decisiones; este fichero
registra qué se va a hacer y cuándo. Si algo de aquí contradice un ADR
antiguo, manda este roadmap + el ADR más reciente.

## Estado actual (línea 0.5.x)

- `detect`: detección de hardware (CUDA/ROCm/OpenVINO/Vulkan/Metal/CPU),
  catálogo de runtimes de llama.cpp embebido y sincronizado semanalmente,
  recomendación de modelo GGUF con scoring multifactor (schema v1–v3, v5).
- `benchmark`: proxy benchmark real con `llama-bench` (b11177), extrapolación
  calibrada y selección por `--min-ts` (schema v4).
- Descubrimiento de modelos: API propia `catalog/v1`
  (`catalog.npuniverse.com`) → snapshot verificado de
  `NPUniverseDev/model-catalog` → caché local → HF (solo en `--source auto`).
  Sin token de HF obligatorio.
- Releases automáticas con Release Please (PR `chore(main): release X.Y.Z`)
  y publicación de binarios con GoReleaser en tag.

## Hecho en 0.5.x (estabilización)

- [x] Repositorio migrado a la org `NPUniverseDev` (módulo Go, badges,
      `$schema` en `npuniversedev.github.io`). La ruta antigua
      `github.com/Ericson246/npu-optimize` sigue resolviendo por redirect
      de GitHub, pero la canónica es la nueva.
- [x] CI verde y reproducible: lint fijado (`golangci-lint v2.4.0`),
      matriz Ubuntu+Windows, `-race` en Linux, gate de cobertura ≥40%,
      smoke `--help` en cada PR.
- [x] Catálogo de modelos unificado con NPU-Check (`catalog/v1`):
      prefiltro por `ram_min_mb`/`file_size_mb`, hashes del catálogo,
      snapshot verificado por SHA256 y caché offline.

- [x] Catálogo de runtimes: copia pública y embebida sincronizadas en el
      mismo commit; `sha256` desde el `digest` de la API de GitHub.
- [x] #14 `no_mmap: true` con offload completo a GPU; #13 `cache_ram`
      calculado en `inference_params` (schema v5 formaliza ambos).
- [x] Versión única de verdad: `--llama-bench-version` deriva de
      `constants.LlamaBenchVersion`; versión del tool vía ldflags/buildinfo.

## Siguiente minor (0.5.x, tras estabilizar)

- [ ] Verificación de integridad al descargar `llama-bench` y el GGUF proxy
      (SHA256 esperado frente a `runtime_recommendation.sha256` y catálogo).
- [ ] Fuzzing nocturno del parser GGUF como job programado (corpus semilla
      en repo y fuzz manual ya han endurecido el parser: overflow en
      longitudes u64, `skipValue` sin límites y bucle de metadatos sin
      chequeo de error corregidos).
- [ ] Subir cobertura por paquete: `cmd` ≥50%, `hwinfo` ≥60%,
      `sync-catalog` ≥70% (hoy por debajo; gate global en 40%).
- [ ] Validación completa de salida contra `docs/schemas/*.json` en CI
      (hoy: test estructural de contrato + goldens de serialización).

## 0.6.x — `optimize` (ADR-008)

Comando `optimize`: descarga el modelo candidato real y ejecuta un barrido
completo (`llama-bench` con fit + sweep de MoE/MTP/KV/speculative) para
maximizar precisión sobre la recomendación del `benchmark`. Requiere schema
v6 y decisión de descarga/verificación de integridad (ver arriba).

## Bloqueado / futuro

- **Qualcomm Hexagon NPU (#5)**: bloqueado hasta que existan builds de
  llama.cpp con `GGML_HEXAGON=ON` en `NPUniverseDev/llama.cpp` (el upstream
  no publica binarios). Cuando existan: runtimes `android/windows/linux-
  hexagon`, detección FastRPC y prioridad Hexagon > Vulkan > CPU.
- Subcomando `runtime download/extract/verify` (ADR-006, futuro): hoy
  `npu-optimize` solo recomienda el runtime; el cliente (NPU Agent) descarga.
- Plataformas: Android (`.so` vía FFI) e iOS siguen fuera de alcance.

## No-objetivos

- Soportar motores distintos de llama.cpp (`backend.Interface` queda como
  abstracción interna, una sola implementación).
- Descargar modelos en `detect`: seguirá siendo dry-run siempre.
