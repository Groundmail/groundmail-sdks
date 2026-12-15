<?php

// Router for `php -S`: answers with what it received, or a 404 when the URL names `missing`, so
// tests can check the bytes the SDK really sends over HTTP.

declare(strict_types=1);

header('Content-Type: application/json');
if (str_contains($_SERVER['REQUEST_URI'], 'missing')) {
    http_response_code(404);
    echo json_encode(['error' => ['message' => 'Contact not found', 'code' => 'not_found']]);

    return;
}
http_response_code(202);
echo json_encode(['import' => [
    'method' => $_SERVER['REQUEST_METHOD'],
    'uri' => $_SERVER['REQUEST_URI'],
    'content_type' => $_SERVER['CONTENT_TYPE'] ?? null,
    'authorization' => $_SERVER['HTTP_AUTHORIZATION'] ?? null,
    'body' => file_get_contents('php://input'),
]], JSON_UNESCAPED_UNICODE);
