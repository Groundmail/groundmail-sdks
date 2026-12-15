<?php

declare(strict_types=1);

namespace Groundmail\Tests;

use Groundmail\Client;
use Groundmail\GroundmailError;
use PHPUnit\Framework\TestCase;

/** Raw bodies (CSV imports, batches) over real HTTP, against a local `php -S` echo server. */
final class HttpClientRawTest extends TestCase
{
    /** How long to wait for the local server to accept connections. */
    private const STARTUP_SECONDS = 5;

    /** @var resource|null */
    private static $server = null;

    private static string $baseUrl = '';

    public static function setUpBeforeClass(): void
    {
        $probe = stream_socket_server('tcp://127.0.0.1:0');
        if ($probe === false) {
            return;
        }
        $address = (string) stream_socket_get_name($probe, false);
        fclose($probe);

        $command = [PHP_BINARY, '-S', $address, __DIR__.'/fixtures/echo-server.php'];
        $process = proc_open($command, [1 => ['file', '/dev/null', 'w'], 2 => ['file', '/dev/null', 'w']], $pipes);
        if (!is_resource($process)) {
            return;
        }
        self::$server = $process;

        $deadline = microtime(true) + self::STARTUP_SECONDS;
        while (microtime(true) < $deadline) {
            $connection = @stream_socket_client('tcp://'.$address, $errno, $errstr, 0.2);
            if ($connection !== false) {
                fclose($connection);
                self::$baseUrl = 'http://'.$address;

                return;
            }
            usleep(50_000);
        }
    }

    public static function tearDownAfterClass(): void
    {
        if (self::$server !== null) {
            proc_terminate(self::$server);
            proc_close(self::$server);
            self::$server = null;
        }
    }

    private function client(): Client
    {
        if (self::$baseUrl === '') {
            self::markTestSkipped('could not start a local PHP server');
        }

        return new Client('gm_test_key', self::$baseUrl);
    }

    public function testACsvImportSendsTheBytesAsTextCsv(): void
    {
        $csv = "email,first_name\nyuki@example.com,雪\n";
        $echo = $this->client()->contacts->imports->create($csv, 'signup_form', list: 'news/letter');

        self::assertSame('POST', $echo['method']);
        self::assertSame('/contacts/imports?consent_source=signup_form&list=news%2Fletter', $echo['uri']);
        self::assertSame('text/csv', $echo['content_type']);
        self::assertSame('Bearer gm_test_key', $echo['authorization']);
        self::assertSame($csv, $echo['body']);
    }

    public function testABatchSendsUnescapedUtf8Json(): void
    {
        // The echo server answers with an `import` envelope, which batch returns whole.
        $echo = $this->client()->contacts->batch([['email' => 'yuki@example.com', 'first_name' => '雪']], 'signup_form')['import'];

        self::assertSame('application/json', $echo['content_type']);
        self::assertSame('{"consent_source":"signup_form","contacts":[{"email":"yuki@example.com","first_name":"雪"}]}', $echo['body']);
    }

    public function testA404ThrowsNotFound(): void
    {
        $client = $this->client();

        try {
            $client->contacts->get('missing');
            self::fail('Expected a GroundmailError');
        } catch (GroundmailError $error) {
            self::assertSame(404, $error->status);
            self::assertSame('not_found', $error->errorCode);
        }
    }

    public function testA404OnARawBodyThrowsNotFound(): void
    {
        $client = $this->client();

        try {
            $client->contacts->imports->create("email\n", 'signup_form', list: 'missing');
            self::fail('Expected a GroundmailError');
        } catch (GroundmailError $error) {
            self::assertSame(404, $error->status);
            self::assertSame('not_found', $error->errorCode);
        }
    }
}
