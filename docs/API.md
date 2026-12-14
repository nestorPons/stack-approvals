# API

Tres superficies sobre el mismo `store`. La CLI está implementada; HTTP y MCP
son el contrato previsto para F2 y F3.

## CLI (implementada)

| Comando | Opciones principales |
|---|---|
| `init` | `--dir` |
| `doctor` | `--dir` |
| `propose` | `--action --summary --payload\|--payload-json --target --preview --risk --cost --ttl --agent --run --meta --json` |
| `list` | `--status --limit --json` |
| `show <id>` | `--json` |
| `approve <id>` | `--note --approver --json` |
| `reject <id>` | `--note --approver --json` |
| `token <id>` | `--ttl --rotate` |
| `consume <token>` | `--outcome ok\|error --detail` |
| `audit` | `--verify --limit --json` |

Códigos de salida: `0` correcto, `1` error de negocio, `2` uso incorrecto.

## HTTP local (F2)

Solo `127.0.0.1` o socket Unix. Dos grupos de rutas con autenticación distinta:
agente (crear/consultar) y aprobador (decidir).

| Método | Ruta | Actor | Función |
|---|---|---|---|
| POST | `/v1/proposals` | agente | crear propuesta |
| GET | `/v1/proposals/{id}` | ambos | estado |
| GET | `/v1/proposals?status=pending` | ambos | bandeja |
| POST | `/v1/proposals/{id}/decision` | aprobador | aprobar/rechazar |
| POST | `/v1/proposals/{id}/token` | agente | emitir token |
| POST | `/v1/tokens/consume` | conector | reportar ejecución |
| GET | `/v1/audit` | aprobador | eventos |
| GET | `/v1/audit/verify` | aprobador | integridad |

### Crear propuesta

```http
POST /v1/proposals
Content-Type: application/json

{
  "action": "erp.invoice.create",
  "target": "ERP",
  "summary": "Crear factura F-2026-001 a Talleres Pérez",
  "preview": "12.500,00 € · vence 2027-01-10",
  "risk": "high",
  "cost_cents": 12500,
  "expires_in": "30m",
  "payload": { "customer": "Talleres Pérez", "amount": 12500 }
}
```

Respuesta: `201` con `id`, `status`, `expires_at`, `payload_hash`.

### Decidir

```http
POST /v1/proposals/{id}/decision
Content-Type: application/json

{ "decision": "approve", "note": "OK contra pedido 88" }
```

Respuesta: `200` con el estado resultante. Rechaza `409` si la propuesta ya no
está pendiente o ha caducado.

### Consumir

```http
POST /v1/tokens/consume
Authorization: Bearer <token>

{ "outcome": "ok", "detail": "factura 42 creada" }
```

Respuesta: `200` o `409` (`used`, `expired`, `payload_mismatch`).

## MCP (F3)

Mismo servidor `stdio` que `stackdocs`. Herramientas previstas:

| Herramienta | Actor | Función |
|---|---|---|
| `propose_action` | agente | crear propuesta y devolver `id` |
| `get_proposal` | agente | estado y resultado |
| `list_pending` | aprobador | bandeja |
| `decide_proposal` | aprobador | aprobar/rechazar |
| `issue_token` | agente | obtener capacidad (solo tras aprobación) |
| `consume_token` | conector | registrar ejecución |
| `verify_audit` | aprobador | integridad de la cadena |

Regla: el servidor MCP que carga un agente **no** expone herramientas de
decisión. El canal humano es CLI/TUI/HTTP.

## Errores

| Código | Significado |
|---|---|
| `not_found` | propuesta o token inexistente |
| `invalid_state` | transición no permitida o caducada |
| `token_used` | el token ya se consumió |
| `token_expired` | fuera de vigencia |
| `payload_mismatch` | el hash no corresponde al payload aprobado |

Los mensajes no incluyen contenido de payloads ni datos personales.
