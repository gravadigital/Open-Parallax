# Parameters

| Parameter | Value | Variable | Origin |
|---|---|---|---|
| tamaño máximo de propuesta | 10 MB | `MAX_FILE_SIZE=10485760` (bytes) | initial |
| vencimiento del enlace de verificación | 24 horas | `EMAIL_VERIFICATION_TTL_HOURS=24` | #639 |
| intervalo entre enlaces de verificación | 1 minuto por cuenta | `EMAIL_VERIFICATION_RESEND_INTERVAL_SECONDS=60` | #639 |
| límite de intentos de verificación | 20 por minuto por cliente | `EMAIL_VERIFICATION_RATE_LIMIT_PER_MINUTE=20` | #639 |
| límite de intentos de inicio de sesión | 10 por minuto por cliente | `LOGIN_RATE_LIMIT_PER_MINUTE=10` | #650 |
| límite de intentos de registro | 5 por minuto por cliente | `REGISTRATION_RATE_LIMIT_PER_MINUTE=5` | #650 |
| límite de intentos de recuperación | 3 por minuto por cliente | `PASSWORD_RECOVERY_RATE_LIMIT_PER_MINUTE=3` | #650 |
| máximo de invitados por evento | 200 emails | `MAX_EVENT_INVITATIONS=200` | #156 |
| umbral de buen evaluador de la exigencia flexible | 0,6 | `QUALITY_FLEXIBLE_GOOD_THRESHOLD=0.6` | #779 |
| umbral de mal evaluador de la exigencia flexible | 0,35 | `QUALITY_FLEXIBLE_BAD_THRESHOLD=0.35` | #779 |
| umbral de buen evaluador de la exigencia equilibrada | 0,7 | `QUALITY_BALANCED_GOOD_THRESHOLD=0.7` | #779 |
| umbral de mal evaluador de la exigencia equilibrada | 0,45 | `QUALITY_BALANCED_BAD_THRESHOLD=0.45` | #779 |
| umbral de buen evaluador de la exigencia estricta | 0,8 | `QUALITY_STRICT_GOOD_THRESHOLD=0.8` | #779 |
| umbral de mal evaluador de la exigencia estricta | 0,55 | `QUALITY_STRICT_BAD_THRESHOLD=0.55` | #779 |
