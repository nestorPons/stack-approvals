# AGENTS.md — stack-approvals

Lee este fichero entero antes de tocar nada. Después, en este orden:
`docs/ARQUITECTURA.md` → `docs/MODELO-DATOS.md` → `docs/SEGURIDAD.md` →
`docs/PLAN.md`.

## Misión

Añadir una capa de aprobación humana entre un agente y cualquier sistema de
registro, para que una pyme pueda dejar que la IA opere su día a día sin
entregarle las llaves.

El producto **gestiona propuestas, decisiones y autorizaciones**. No ejecuta
acciones, no guarda credenciales ajenas y no conoce los sistemas del cliente.

## Familia de herramientas

Convención cerrada de la familia `stack-*`:

- Repositorio / carpeta: `stack-approvals`
- Ejecutable: `stackapprovals`
- Estado oculto: `.stackapprovals/`
- Servidor MCP: `stackapprovals` (transporte `stdio`)
- `<herramienta>` en minúsculas, sin guiones ni espacios.
- Un repositorio por herramienta; binario instalado en `PATH`.
- Cada herramienta escribe **solo** dentro de su `.stack<herramienta>/`.

## Lo que este proyecto NO hace (no lo añadas aunque parezca útil)

- No es un ERP, un TMS ni una base de datos de negocio.
- No ejecuta la acción aprobada: no tiene conectores ni credenciales.
- No es un framework de agentes ni un orquestador de LLM.
- No es un gestor de secretos.
- No es multi-inquilino ni un servicio en la nube.
- No autentica usuarios contra un directorio corporativo en el MVP.
- No genera documentos ni informes de negocio.
- No escribe logs en Markdown: los cambios se registran en `docs/logs/`.

## Invariantes (no negociables)

1. **Fallo cerrado.** Sin aprobación explícita no se emite token. Ante cualquier
   duda, denegar.
2. **Solo loopback.** HTTP y MCP locales; nunca exponer en `0.0.0.0` por
   defecto.
3. **Token ligado al payload.** `sha256(payload_json)`; cualquier cambio anula
   la autorización.
4. **Uso único.** `used_at` no se reescribe jamás.
5. **Append-only.** `audit_events` no se actualiza ni se borra; la cadena
   `prev_hash → hash` debe verificar.
6. **Sin datos en logs.** Se registran tipos, contadores e identificadores;
   nunca el contenido de un payload ni datos personales.
7. **Permisos mínimos.** Base `0600`, directorio `0700`, `.stackapprovals/`
   fuera de git.
8. **Identidad explícita.** Toda decisión guarda quién la tomó y por qué canal.
9. **Sin dependencias de red obligatorias.** La CLI debe funcionar offline.
10. **No inventar estado.** Una propuesta no es ejecutable hasta que su estado
    persistido lo diga.

## Stack acordado

- Go 1.27+, binario estático, sin cgo.
- SQLite (`modernc.org/sqlite`, puro Go) con WAL.
- Configuración YAML.
- CLI con `flag` estándar; sin framework.
- Auditoría con `crypto/sha256` y cadena de hashes.
- API HTTP local (F2) con `net/http`; MCP (F3) sobre `stdio`.
- Sin dependencias externas de runtime.

## Arquitectura lógica

| Paquete | Responsabilidad | No hace |
|---|---|---|
| `internal/config` | cargar/validar YAML, resolver raíz y rutas | reglas de negocio |
| `internal/model` | tipos, estados, validación, IDs, hashes | persistencia |
| `internal/store` | SQLite, migraciones, transacciones, cadena de auditoría | HTTP, presentación |
| `internal/cli` | comandos y salida humana | lógica de dominio |
| `internal/httpapi` (F2) | API local para agentes y bandeja | ejecución |
| `internal/mcp` (F3) | herramientas MCP | decisión autónoma |

Reglas:

- El estado se lee siempre de la base; nunca de memoria del proceso.
- Cada transición de estado y su evento de auditoría van en la **misma**
  transacción.
- Los errores se devuelven con contexto; no se silencian.

## Modelo de estados

```
pending  → approved | rejected | expired | cancelled
approved → executed | failed | expired
```

Ninguna otra transición es válida. `CanTransition` es la única fuente de
verdad.

## Forma de trabajar

Antes de implementar:

1. Leer este archivo y el README.
2. Consultar `docs/PLAN.md` y comprobar qué está implementado de verdad.
3. Revisar pruebas existentes y el esquema.
4. Proponer cambios pequeños y coherentes con la arquitectura.

Al terminar:

1. `make fmt`, `make vet`, `make test`.
2. Añadir o actualizar pruebas del comportamiento nuevo.
3. Actualizar documentación solo si cambia comportamiento, esquema o
   decisiones.
4. Registrar el cambio en `docs/logs/AAAA-MM-DD-tema.md`.
5. Decir qué está implementado, qué falta y qué limitaciones hay.

## Calidad

- Pruebas unitarias de validación, transiciones, tokens y auditoría.
- Probar que un segundo consumo del token falla.
- Probar que la manipulación de la base rompe `VerifyAudit`.
- No usar tiempo real en pruebas: inyectar `now`.
- `gofmt` obligatorio; `go vet` limpio.
- Nombres de código en inglés; documentación y mensajes de usuario en español.
