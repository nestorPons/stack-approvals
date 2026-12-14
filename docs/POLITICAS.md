# Políticas de aprobación

> Estado: diseño. En F0/F1 toda propuesta requiere una aprobación humana
> explícita. Las reglas de esta página se implementan en F4.

## Principio

**Denegar por defecto.** Una acción no registrada, un payload demasiado grande,
un importe fuera de umbral o una identidad desconocida se tratan como riesgo
alto.

## Registro de acciones

Cada acción ejecutable se declara con su riesgo y su política:

```yaml
actions:
  "erp.invoice.create":
    risk: high
    ttl: 30m
    requires: [approve]
    quorum: 1
  "crm.note.append":
    risk: low
    ttl: 2h
    requires: [approve]
  "mail.draft.reply":
    risk: low
    ttl: 4h
    requires: [approve]
  "mail.send":
    risk: medium
    ttl: 30m
    requires: [approve]
```

Una acción no declarada se comporta como `critical`.

## Niveles de riesgo

| Riesgo | Ejemplos | Regla |
|---|---|---|
| `low` | borrador de correo, nota interna, consulta | 1 aprobación; caducidad larga |
| `medium` | enviar email, actualizar ficha | 1 aprobación; caducidad media |
| `high` | crear factura, modificar pedido, dar de alta cliente | 1–2 aprobaciones; caducidad corta |
| `critical` | pagos, borrados, cambios de precios, accesos | 2 aprobaciones o aprobador designado; caducidad muy corta |

## Reglas previstas

| Regla | Comportamiento |
|---|---|
| Umbral económico | `cost_cents` superior al umbral eleva el riesgo un nivel |
| Quorum | N identidades distintas deben aprobar antes de emitir token |
| Caducidad | `expires_at` se acota con `max_ttl` de la configuración |
| Lista blanca de agentes | identidades no listadas no pueden proponer |
| Lista negra de acciones | nunca ejecutables, aunque se aprueben |
| Separación de funciones | quien propone no puede aprobar su propia propuesta |
| Escalado | si no hay decisión en X minutos, se notifica al siguiente responsable |
| Reversibilidad | las acciones `high`/`critical` deben declarar `undo` o `dry_run` |

## Anti-patrones

- **Autoaprobación**: un agente con permiso de decisión convierte la capa en
  teatro.
- **Aprobación en bloque** sin vista previa: destruye la revisión real.
- **TTL eterno**: una propuesta aprobada hace tres semanas ya no refleja la
  realidad.
- **Payload opaco**: si la persona no puede entender qué va a pasar, no está
  aprobando nada.

## Métricas de una implantación

| Métrica | Para qué |
|---|---|
| % propuestas aprobadas sin editar | calidad del agente |
| % rechazadas y motivo | ajuste de contexto y herramientas |
| tiempo medio de decisión | carga sobre la persona |
| % caducadas | propuestas que ya no sirven |
| acciones por persona y día | aceptación real |

Estas métricas son las que justifican el mantenimiento mensual.
