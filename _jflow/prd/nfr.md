# Non-functional requirements

| ID | Category | Requirement | Target | Scope | Verification | Tested in | Origin |
|---|---|---|---|---|---|---|---|
| NFR-01 | Language, time zone and formats | La interfaz está completa en español neutro y en inglés; el idioma se elige con un selector y se recuerda en el navegador | Todo texto visible sale de los catálogos de ambos idiomas | Web | review | — | initial |
| NFR-02 | Volume | Un evento admite hasta 100 inscritos | 100 inscritos por evento | product | review | — | initial |
| NFR-03 | Compatibility | La web se usa en teléfonos y en escritorio | Diseño adaptable a ambos anchos | Web | review | — | initial |
| NFR-04 | Privacy and compliance | Las respuestas de error no revelan detalles internos: ninguna incluye el texto de un error de la base de datos, del almacenamiento, del envío de email, del análisis del token de sesión ni de una falla interna al calcular o generar; lo que falló queda en el log del servicio. El detalle de validación de los datos recibidos (ACC-E1, EVE-E1, VOT-E5, VOT-E21) se conserva | Toda falla interna responde solo su código y un mensaje fijo; el rechazo de un token responde un mensaje fijo | api | test | #652 | #652 |
