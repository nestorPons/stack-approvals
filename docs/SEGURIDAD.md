# Seguridad

## Modelo de confianza

| Sujeto | Confianza |
|---|---|
| Persona aprobadora | alta, pero puede equivocarse o ser manipulada |
| Agente | **baja**: puede alucinar, ser inyectado o estar comprometido |
| Conector | media: código propio, pero con credenciales reales |
| Sistema de registro | alta: es la verdad de negocio |
| `stackapprovals` | alta: superficie pequeña, sin red externa |

El agente se trata siempre como no confiable. La aprobación humana es el único
punto que convierte una intención en una acción permitida.

## Amenazas y mitigaciones

| Amenaza | Mitigación | Estado |
|---|---|---|
| El agente ejecuta sin aprobación | el conector exige token; sin token no hay acción | depende del conector |
| Aprobar A y ejecutar B | token ligado a `sha256(payload)` | implementado |
| Reutilizar una aprobación | token de un solo uso (`used_at`) | implementado |
| Aprovechar una aprobación vieja | `expires_at` + `max_ttl` | implementado |
| Manipular la auditoría | cadena de hashes + `audit --verify` | implementado |
| Robar el fichero de la base | permisos `0600`/`0700`, fuera de git | implementado |
| Inyección de prompt que pide acciones | la acción se detiene en la bandeja humana | implementado por diseño |
| Suplantar a un aprobador | identidad local; en F4 roles y firmas | parcial |
| Fuga de PII en payloads | redacción de payloads y `stack-anonymizer` | F6 |
| Agente que aprueba sus propuestas | el MCP de agente no expone decisión | F3 |
| Fuerza bruta sobre tokens | 256 bits de entropía | implementado |

## Límites honestos

- Si el atacante controla el proceso del conector, controla las credenciales:
  approvals no puede impedirlo. Por eso el conector debe ser pequeño y auditable.
- La cadena de hashes detecta manipulación, no la impide. Para impedirla haría
  falta un anclaje externo (firma, WORM, otro host).
- No hay cifrado en reposo: la base confía en los permisos del sistema de
  ficheros y en el cifrado del disco.
- Un payload aprobado puede contener datos personales; la retención y redacción
  son responsabilidad de la implantación (RGPD).
- No sustituye un control de acceso corporativo: no hay SSO en el MVP.

## Reglas de implementación

1. `httpapi` escucha solo en `127.0.0.1` o socket Unix; nunca `0.0.0.0`.
2. Los logs de proceso no incluyen payloads, notas ni secretos.
3. El token en claro se imprime una vez y no se guarda.
4. `token_hash` usa prefijo de dominio para evitar reutilización entre
   contextos.
5. Toda decisión guarda `approver` y `channel`.
6. Las comparaciones de secretos se hacen sobre hash, no por igualdad directa.
7. Los errores hacia el agente no revelan existencia de propuestas ajenas más
   allá de su propio `id`.

## Checklist para una pyme

- [ ] `.stackapprovals/` fuera de git y del backup compartido sin cifrar
- [ ] copia de seguridad probada (restaurar en otra ruta)
- [ ] aprobadores nominales, no cuentas compartidas
- [ ] acciones `high`/`critical` con `dry_run` o `undo`
- [ ] revisión mensual de la bandeja de caducadas
- [ ] política de retención de payloads acordada por escrito
- [ ] `stack-anonymizer` activo si el agente usa un LLM externo
