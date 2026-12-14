# 2026-12-11 — Inicialización de stack-approvals (F0 + F1)

## Qué se creó

Proyecto nuevo `stack-approvals` siguiendo la convención de la familia
`stack-*`: Go, SQLite, CLI, estado oculto en `.stackapprovals/`.

- `cmd/stackapprovals` + `internal/{cli,config,model,store}`.
- Esquema v1: `proposals`, `decisions`, `tokens`, `executions`,
  `audit_events` con cadena de hashes.
- Comandos: `init`, `doctor`, `propose`, `list`, `show`, `approve`, `reject`,
  `token`, `consume`, `audit`, `version`.
- Documentación: arquitectura, modelo de datos, API, políticas, seguridad y
  plan.
- Pruebas: ciclo completo, token de un solo uso, rechazo, caducidad, payload
  manipulado y auditoría alterada.

## Decisiones

1. **El servicio no ejecuta acciones.** Entrega un token de un solo uso al
   conector; así no acumula credenciales de los sistemas del cliente.
2. **Token ligado a `sha256(payload_json)`.** Evita aprobar una cosa y ejecutar
   otra.
3. **SQLite + Go**, igual que `stack-docs`, para operación cero.
4. **Estado fuera de git** (`.stackapprovals/`), porque contiene payloads y
   decisiones de cliente.
5. **CLI primero**, para que HTTP y MCP se apoyen en el mismo `store`.

## Verificación

```
make test      → ok (internal/store)
stackapprovals init / doctor / propose / approve / token / consume / audit
→ cadena íntegra con 4 eventos
```

## Limitaciones actuales

- Sin API HTTP ni MCP (F2/F3).
- Sin políticas de quorum ni umbrales (F4).
- Sin notificaciones (F5).
- Sin redacción de payloads (F6).
- Un token emitido y perdido bloquea la propuesta hasta `--rotate`.
