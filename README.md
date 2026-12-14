# stack-approvals

Capa de **aprobación humana** para agentes que operan sobre sistemas que ya
existen (ERP, TMS, correo, WhatsApp, bases de datos).

> Un agente **propone**; una persona **decide**; el conector **ejecuta** con una
> capacidad de un solo uso ligada al payload exacto que se aprobó.

No es un ERP, no es un framework de agentes, no ejecuta acciones y no guarda
credenciales de terceros.

## Qué resuelve

El punto donde mueren casi todos los pilotos de IA en una pyme: el momento en
que el agente tiene que *escribir* en el sistema de verdad. `stack-approvals`
añade las cuatro piezas que un responsable necesita para firmar:

| Pieza | Implementación |
|---|---|
| Revisión | resumen + vista previa + payload íntegro + riesgo + coste |
| Decisión | aprobar / rechazar con identidad, nota y canal |
| Autorización | token de un solo uso, caducable y ligado al hash del payload |
| Prueba | auditoría append-only encadenada por hash |

## Estado

| Fase | Contenido | Estado |
|---|---|---|
| F0 | esquema, `init`, `doctor`, auditoría | implementado |
| F1 | ciclo completo, tokens, ejecución | implementado |
| F2 | API HTTP local + bandeja TUI | planificado |
| F3 | servidor MCP + integración OpenCode | planificado |
| F4 | políticas: umbrales, quorum, caducidad, lista blanca | planificado |
| F5 | notificaciones (email, webhook, WhatsApp) | planificado |
| F6 | exportación, backup, integración con `stack-anonymizer` | planificado |

Detalle y gates en [`docs/PLAN.md`](docs/PLAN.md).

## Instalación

Requiere Go 1.27+.

```bash
make build          # binario ./stackapprovals
make install        # ~/.local/bin/stackapprovals
```

## Uso rápido

```bash
cd mi-proyecto
stackapprovals init

# El agente propone (normalmente lo hará vía API/MCP en F2/F3)
stackapprovals propose \
  --action erp.invoice.create \
  --target ERP \
  --risk high \
  --cost 12500 \
  --summary "Crear factura F-2026-001 a Talleres Pérez" \
  --preview "12.500,00 € · vence 2027-01-10" \
  --payload-json '{"customer":"Talleres Pérez","amount":12500}'

stackapprovals list
stackapprovals show <id>
stackapprovals approve <id> --note "OK contra pedido 88"
stackapprovals token <id>            # una sola vez; caduca
stackapprovals consume <token> --detail "factura 42 creada"
stackapprovals audit --verify
```

## Comandos

| Comando | Función |
|---|---|
| `init` | crea `.stackapprovals/`, `config.yaml` y la base |
| `doctor` | configuración, esquema, cadena de auditoría, permisos |
| `propose` | registra una propuesta pendiente |
| `list` / `show` | consulta |
| `approve` / `reject` | decisión humana |
| `token` | emite la capacidad de ejecución (`--rotate` reemplaza) |
| `consume` | registra el resultado de la ejecución |
| `audit` | consulta o verifica la cadena |
| `version` | versión |

## Estados

```
pending ──approve──▶ approved ──consume ok────▶ executed
   │                    └─────consume error──▶ failed
   ├──reject──────────▶ rejected
   ├──caducidad───────▶ expired
   └──cancelación─────▶ cancelled
```

## Garantías

1. **Fallo cerrado**: sin aprobación no hay token; sin token el conector no
   debe ejecutar.
2. **El payload no se puede sustituir**: el token se liga a `sha256(payload)`.
   Si cambia un byte, no vale.
3. **Uso único**: un token consumido no autoriza una segunda ejecución.
4. **Trazabilidad**: toda transición deja un evento en una cadena de hashes;
   `audit --verify` detecta cualquier manipulación del fichero.
5. **Local-first**: SQLite, sin red por defecto, sin telemetría, sin servicios
   externos.
6. **Datos sensibles**: la base se crea con permisos `0600` y `.stackapprovals/`
   se excluye de git.

## Documentación

- [`docs/ARQUITECTURA.md`](docs/ARQUITECTURA.md)
- [`docs/MODELO-DATOS.md`](docs/MODELO-DATOS.md)
- [`docs/API.md`](docs/API.md)
- [`docs/POLITICAS.md`](docs/POLITICAS.md)
- [`docs/SEGURIDAD.md`](docs/SEGURIDAD.md)
- [`docs/PLAN.md`](docs/PLAN.md)
