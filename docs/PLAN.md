# Plan

## Fases

| Fase | Entregable | Gate | Estado |
|---|---|---|---|
| **F0** | esquema SQLite, `init`, `doctor`, auditoría encadenada | `doctor` verde y `audit --verify` | ✅ |
| **F1** | ciclo completo: proponer, decidir, token, consumir | pruebas de transiciones, token único, tamper | ✅ |
| **F2** | API HTTP local + bandeja TUI | dos procesos, un escritor; sin abrir puertos | ⏳ |
| **F3** | MCP (agente y aprobador) + skill de OpenCode | agente propone, persona decide desde la TUI | ⏳ |
| **F4** | políticas: umbrales, quorum, listas, escalado | pruebas de denegación por defecto | ⏳ |
| **F5** | notificaciones: email, webhook, WhatsApp | aprobación sin abrir la terminal | ⏳ |
| **F6** | redacción de payloads, export, backup, `stack-anonymizer` | restaurar y verificar en otra máquina | ⏳ |

## F0 · detalle (hecho)

1. `init` crea `.stackapprovals/`, `config.yaml` y la base; añade la exclusión
   a `.gitignore`.
2. `doctor` comprueba: raíz, configuración, esquema, cadena de auditoría,
   caducidades y permisos `0600`.
3. Esquema v1 con `proposals`, `decisions`, `tokens`, `executions` y
   `audit_events`.
4. Pruebas: ciclo completo, token único, rechazo, caducidad, payload
   manipulado, auditoría alterada.

## F1 · detalle (hecho)

- `propose` compacta el JSON, valida tamaño, calcula hash y persiste.
- `approve`/`reject` con nota, identidad y canal.
- `token` emite capacidad de un solo uso; `--rotate` reemplaza la anterior.
- `consume` registra resultado y cierra la propuesta.
- Toda transición escribe su evento en la misma transacción.

## F2 · detalle

1. `stackapprovals serve` con `net/http`, bind en `127.0.0.1` o socket Unix.
2. Autenticación local por fichero de tokens con permisos `0600`; roles
   `agent` y `approver`.
3. Bandeja TUI: pendientes, detalle, aprobar/rechazar, ver payload.
4. Pruebas de integración con `httptest`; ninguna prueba abre red externa.

## F3 · detalle

1. Servidor MCP `stdio` reutilizando el `store`.
2. Dos perfiles: `agent` (proponer/consultar) y `approver` (decidir/auditar).
3. Skill de OpenCode: cuando una herramienta destructiva esté a punto de
   ejecutarse, se convierte en propuesta.
4. Probar que el perfil de agente **no** puede decidir.

## F4 · detalle

- Registro de acciones con riesgo, TTL y quorum.
- Umbral económico → elevación de riesgo.
- Lista blanca de agentes y lista negra de acciones.
- Separación proponente/aprobador.
- Escalado por tiempo.

## F5 · detalle

- Notificación por email (SMTP) y webhook genérico.
- Adaptador de WhatsApp Business API como conector opcional.
- Enlaces de decisión con token de un solo uso y caducidad corta.
- **Nunca** incluir el payload en la notificación.

## F6 · detalle

- Redacción de payloads conservando hash y eventos.
- Exportación CSV/JSON de propuestas y auditoría.
- `stackapprovals backup` usando la API de backup de SQLite.
- Gancho opcional a `stack-anonymizer` para previsualizar sin PII.
- Restaurar en otra ruta y verificar la cadena.

## Riesgos

| Riesgo | Mitigación |
|---|---|
| El conector ignora el token | checklist de integración + prueba de humo |
| Aprobaciones en bloque sin revisar | vista previa obligatoria y métricas de edición |
| Crecimiento del alcance hacia ERP | no ejecutar acciones; sin conectores propios |
| Base corrupta | WAL + `sqlite3 .backup` + `doctor` diario |
| Deriva de políticas | registro de acciones versionado en `config.yaml` |
| Fatiga de aprobaciones | umbrales, caducidad y agrupación por lote (F4) |

## Decisiones

| # | Decisión |
|---|---|
| 1 | Go + SQLite, coherente con `stack-docs` |
| 2 | El servicio no ejecuta acciones |
| 3 | Token ligado al hash del payload |
| 4 | Auditoría append-only con hash chain |
| 5 | CLI antes que HTTP y MCP |
| 6 | Estado fuera de git |

## Pendiente de decidir

- Formato de identidad de aprobadores en F4 (usuario local, email, clave
  pública).
- Si el quorum se cuenta por identidad o por rol.
- Política por defecto de retención de payloads.
