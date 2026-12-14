# Arquitectura

## Vista general

```
   agente (OpenCode, n8n, script)
        │  propone
        ▼
┌──────────────────────────────┐
│ stackapprovals               │
│  · propuestas                │
│  · decisiones humanas        │
│  · tokens de un solo uso     │
│  · auditoría encadenada      │
└──────────────┬───────────────┘
               │ aprobación + token
               ▼
      conector / herramienta
      (escribe en ERP, TMS,
       correo, WhatsApp…)
               │
               ▼
        sistema de registro
```

La pieza clave es la **separación de poderes**:

| Actor | Puede | No puede |
|---|---|---|
| Agente | crear propuestas, consultar su estado | aprobar, emitir tokens |
| Persona | aprobar, rechazar, pedir cambios | ejecutar directamente |
| Conector | consumir un token válido y ejecutar | fabricar aprobaciones |
| `stackapprovals` | registrar, autorizar, auditar | ejecutar, guardar credenciales |

Si el servicio ejecutara las acciones tendría que guardar credenciales de todos
los sistemas del cliente y se convertiría en un ERP. No lo hace.

## Componentes

| Componente | Responsabilidad | Estado |
|---|---|---|
| `config` | YAML, raíz del proyecto, rutas | implementado |
| `model` | estados, transiciones, IDs, hashes, validación | implementado |
| `store` | SQLite, migraciones, transacciones, auditoría | implementado |
| `cli` | comandos y presentación | implementado |
| `httpapi` | API local para agentes y bandeja | F2 |
| `tui` | bandeja de pendientes en terminal | F2 |
| `mcp` | herramientas para agentes | F3 |
| `notify` | email, webhook, WhatsApp | F5 |

## Flujo de una acción

```
1. Agente   → propose(action, payload, summary, preview, risk, cost)
2. Store    → INSERT proposal + audit "proposal.created"
3. Persona  → decide(approve|reject, note)
4. Store    → UPDATE status + INSERT decision + audit
5. Agente   → token(proposal)                    ← solo si approved
6. Store    → INSERT token (hash) + audit "token.issued"
7. Conector → verify payload_hash, ejecutar, consume(token, outcome)
8. Store    → UPDATE executed|failed + INSERT execution + audit
```

Entre el paso 3 y el 4 no hay ventana: el estado y el evento van en la misma
transacción SQLite.

## Topologías de despliegue

| Escenario | Montaje |
|---|---|
| Portátil del consultor | binario + `.stackapprovals/` en el proyecto |
| Mini-PC en la oficina | servicio systemd de usuario, API en loopback |
| Varios agentes, una persona | API local + bandeja TUI (F2) |
| Varias personas | API + roles y quorum (F4), nunca exponer a Internet |
| Datos sensibles | `stack-anonymizer` delante del LLM; approvals nunca ve el prompt |

## Relación con la familia

| Herramienta | Relación |
|---|---|
| `stack-docs` | documenta el proceso y las políticas; approvals no lo necesita para funcionar |
| `stack-anonymizer` | protege lo que sale al modelo; approvals protege lo que entra al sistema |
| `stack-memory` | memoria del agente; no sustituye la trazabilidad de approvals |

Ninguna depende de otra en tiempo de ejecución. La integración es por
convención de archivos y variables, no por acoplamiento de código.

## Decisiones de diseño

1. **No ejecutar**: la capacidad se entrega al conector, no al servicio.
2. **Token ligado al hash**: evita aprobar A y ejecutar B.
3. **SQLite**: cero operación, copia de seguridad = copiar un fichero.
4. **Auditoría con hash chain**: barata, verificable y suficiente para una pyme.
5. **CLI primero**: la API y el MCP se construyen sobre el mismo store, no al
   revés.
