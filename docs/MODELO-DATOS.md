# Modelo de datos

SQLite en `.stackapprovals/approvals.db`. Esquema versionado en
`internal/store/schema/`. WAL, `foreign_keys=ON`, un solo escritor.

## Tablas

### `proposals`

| Campo | Tipo | Notas |
|---|---|---|
| `id` | TEXT PK | `milisegundos-16hex`, ordenable |
| `created_at`, `expires_at` | TEXT | RFC3339Nano en UTC |
| `agent`, `run_id` | TEXT | quién propone y en qué ejecución |
| `action` | TEXT | clave estable, p. ej. `erp.invoice.create` |
| `target` | TEXT | sistema/entidad destino |
| `summary` | TEXT | ≤ 500 caracteres, lo que lee la persona |
| `payload_json` | TEXT | JSON compacto; **exactamente** lo aprobado |
| `payload_hash` | TEXT | `sha256(payload_json)` |
| `preview` | TEXT | diff, campos o cuerpo que verá la persona |
| `risk` | TEXT | `low · medium · high · critical` |
| `cost_cents` | INTEGER | coste estimado de la acción |
| `status` | TEXT | ver estados |
| `metadata_json` | TEXT | datos auxiliares del agente |

Invariantes:

- `payload_hash == sha256(payload_json)` (se valida al insertar).
- `expires_at > created_at`.
- `summary` no vacío.

### `decisions`

Una fila por veredicto. Nunca se actualiza.

| Campo | Notas |
|---|---|
| `proposal_id` | FK a `proposals` |
| `approver` | identidad de la persona |
| `decision` | `approve` · `reject` |
| `note` | motivo o referencia |
| `channel` | `cli` · `tui` · `http` · `mcp` |
| `created_at` | RFC3339Nano |

### `tokens`

| Campo | Notas |
|---|---|
| `proposal_id` | UNIQUE: un token vigente por propuesta |
| `payload_hash` | copia del hash aprobado |
| `token_hash` | `sha256("stackapprovals.token|" + secreto)`; el valor claro no se guarda |
| `issued_at`, `expires_at` | vigencia |
| `used_at` | `NULL` hasta el consumo |

Reglas:

- Solo se emite si `status = approved`.
- `--rotate` borra el token anterior y emite uno nuevo (misma aprobación).
- Consumir dos veces devuelve `ErrTokenUsed`.
- Un token caducado no se acepta.

### `executions`

Resultado reportado por el conector: `outcome` (`ok` · `error`), `detail`.

### `audit_events`

Append-only. `seq` autoincremental.

```
hash = sha256(prev_hash ⧺ at ⧺ kind ⧺ actor ⧺ proposal_id ⧺ payload_hash)
```

`prev_hash` del primer evento es `genesis`. `VerifyAudit` recalcula la cadena
completa; cualquier `UPDATE`/`DELETE` produce un fallo.

Tipos de evento: `proposal.created`, `proposal.approved`,
`proposal.rejected`, `proposal.expired`, `proposal.executed`,
`proposal.failed`, `token.issued`.

## Máquina de estados

```
pending ──▶ approved ──▶ executed
   │            └─────▶ failed
   ├──▶ rejected
   ├──▶ expired
   └──▶ cancelled
```

`CanTransition` es la única fuente de verdad. Un estado desconocido invalida la
propuesta.

## Retención

| Dato | Política |
|---|---|
| Propuestas y decisiones | permanentes por defecto (auditoría) |
| Payloads | pueden redactarse pasados N días; el hash y el evento se conservan |
| Tokens | se pueden purgar al caducar; el evento de auditoría queda |
| Base | copia de seguridad = copiar el fichero (con WAL, usar `sqlite3 .backup`) |

La redacción de payloads (mantener hash + metadatos y borrar contenido) está
planificada en F6.
