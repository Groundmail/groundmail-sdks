<?php

declare(strict_types=1);

namespace Groundmail\Tests;

use PHPUnit\Framework\TestCase;

final class AutoloadTest extends TestCase
{
    /**
     * Apps that installed an older release keep its autoload rules in their composer.lock
     * (the Laravel package's lock still names only `src/Resources.php` in the classmap).
     * A new class therefore has to load by PSR-4 alone: one class per file, named after it.
     */
    private const LEGACY_CLASSMAP_FILES = ['Resources.php'];

    public function testEveryNewClassLoadsByPsr4(): void
    {
        $misplaced = [];
        foreach (glob(__DIR__.'/../src/*.php') ?: [] as $file) {
            $name = basename($file);
            if (in_array($name, self::LEGACY_CLASSMAP_FILES, true)) {
                continue;
            }
            preg_match_all('/^(?:final |abstract |readonly )*(?:class|interface|trait|enum) (\w+)/m', (string) file_get_contents($file), $matches);
            if ($matches[1] !== [basename($name, '.php')]) {
                $misplaced[$name] = $matches[1];
            }
        }

        self::assertSame([], $misplaced, 'each src file must declare exactly one class named after the file');
    }
}
