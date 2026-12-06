/******************************************************************************
 *  File: frontend/src/test/sonarNewCodeRegression.test.ts
 *  Description: Frontend module for sonarNewCodeRegression test, with helpers and types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-26
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

function readSource(path: string) {
  return readFileSync(resolve(process.cwd(), path), 'utf8')
}

function readRepositorySource(path: string) {
  return readFileSync(resolve(process.cwd(), '..', path), 'utf8')
}

describe('SonarQube new-code regressions', () => {
  it('keeps custom select roots labeled for the HTML analyzer', () => {
    const operationLog = readSource('src/views/audit/OperationLog.vue')
    const systemStatus = readSource('src/views/system/SystemStatus.vue')
    const appearanceControls = readSource('src/components/ThemeAppearanceControls.vue')

    expect(operationLog).toMatch(/<Select\s+v-if="isCompactDesktopViewport"\s+v-model="scopeFilter"\s+aria-label="筛选日志范围"/)
    expect(operationLog).toMatch(/<Select\s+v-if="isCompactDesktopViewport"\s+v-model="moduleFilter"\s+aria-label="筛选模块"/)
    expect(systemStatus).toMatch(/<Select\s+v-model="selectedMode"\s+aria-label="刷新模式"/)
    expect(appearanceControls).toMatch(/<Select\s+:model-value="preferences\.fontFamily"\s+data-testid="appearance-font-select"\s+aria-label="字体设置"/)
  })

  it('uses explicit viewport branches and observable route synchronization', () => {
    const viewportHelper = readSource('src/test/listViewport.ts')
    const routeSpec = readSource('e2e/admin-route-transition.spec.ts')

    expect(viewportHelper).not.toContain('query === desktopQuery ?')
    expect(routeSpec).not.toContain('waitForTimeout(')
  })

  it('does not silently discard Firefox feature-detection errors', () => {
    const indexHtml = readSource('index.html')

    expect(indexHtml).not.toContain('catch(e){}')
  })

  it('imports generated frontend and backend coverage before scanning', () => {
    const vitestConfig = readRepositorySource('frontend/vitest.config.ts')
    const workflow = readRepositorySource('.gitea/workflows/sonarqube.yml')

    expect(vitestConfig).toContain("reporter: ['text', 'json', 'html', 'lcov']")
    expect(vitestConfig).toContain("'dist/',")
    expect(vitestConfig).toContain("'tmp/',")
    expect(workflow).toContain('frontend-coverage:')
    expect(workflow).toContain('backend-coverage:')
    expect(workflow).toContain('needs: frontend-coverage')
    expect(workflow).toContain('needs: [frontend-coverage, backend-coverage]')
    expect(workflow).toContain('actions/checkout@11d5960a326750d5838078e36cf38b85af677262')
    expect(workflow).toContain('actions/upload-artifact@ff15f0306b3f739f7b6fd43fb5d26cd321bd4de5')
    expect(workflow).toContain('actions/download-artifact@9bc31d5ccc31df68ecc42ccf4149144866c47d8a')
    expect(workflow).not.toContain('ci-actions/')
    expect(workflow).toContain('npm run test:coverage -- --run')
    expect(workflow).toContain("git ls-files | awk '/^src\\/.*\\.test\\.[^/]+$/'")
    expect(workflow).not.toContain('fd --type f')
    expect(workflow).toContain('--no-file-parallelism')
    expect(workflow).toContain('--minWorkers=1 --maxWorkers=1')
    expect(workflow).toContain('npm run build')
    expect(workflow).toContain('Upload frontend coverage and build')
    expect(workflow).toContain('frontend/dist')
    expect(workflow).toContain('Download frontend coverage and build')
    expect(workflow).toContain('Install frontend analysis dependencies')
    expect(workflow).toContain('npm ci --ignore-scripts')
    expect(workflow).toContain('test -d frontend/dist')
    expect(workflow).toContain('go test -p 1 -coverprofile=coverage.out ./...')
    expect(workflow).toContain('mkdir -p coverage')
    expect(workflow).toContain('node --test --experimental-test-coverage --test-reporter=lcov')
    expect(workflow).toContain('> coverage/node-scripts.lcov')
    expect(workflow).toContain('Node coverage failed; rerunning tests with TAP output.')
    expect(workflow).toContain('node --test "${node_test_files[@]}" >&2 || true')
    expect(workflow).toContain('test -s frontend/coverage/lcov.info')
    expect(workflow).toContain('test -s coverage/node-scripts.lcov')
    expect(workflow).toContain('test -s coverage.out')
    expect(workflow).toContain("sonar_project_version=\"$(node -p \"require('./frontend/package.json').version\")\"")
    expect(workflow).toContain('-Dsonar.projectVersion="$sonar_project_version"')
    expect(workflow).toContain("sonar_javascript_lcov='frontend/coverage/lcov.info,coverage/node-scripts.lcov'")
    expect(workflow).toContain('-Dsonar.javascript.lcov.reportPaths="$sonar_javascript_lcov"')
    expect(workflow).toContain('-Dsonar.go.coverage.reportPaths=coverage.out')
    expect(workflow).toContain("sonar_exclusions='frontend/public/fonts/**,sdk/cpp/third_party/**,sdk/cpp/src/pb/**,sdk/csharp/src/HexLM.Sdk/Messages.g.cs,sdk/go/termv1/term.pb.go,sdk/python/src/hexlm/messages.py'")
    expect(workflow).toContain('-Dsonar.exclusions="$sonar_exclusions"')
  })

  it('classifies test-only files and non-Linux native SDKs outside production coverage', () => {
    const workflow = readRepositorySource('.gitea/workflows/sonarqube.yml')

    expect(workflow).toContain('-Dsonar.tests=.')
    expect(workflow).toContain("sonar_test_inclusions='**/*_test.go,frontend/e2e/**/*.ts,frontend/src/**/*.test.ts,frontend/src/test/**/*.ts,internal/sdktest/**,scripts/**/*.test.mjs,sdk/cpp/tests/**,sdk/csharp/tests/**,sdk/python/tests/**'")
    expect(workflow).toContain('-Dsonar.test.inclusions="$sonar_test_inclusions"')
    expect(workflow).toContain("sonar_coverage_exclusions='sdk/*/gen/**,sdk/cpp/src/**,sdk/csharp/src/**,sdk/python/src/**'")
    expect(workflow).toContain('-Dsonar.coverage.exclusions="$sonar_coverage_exclusions"')
  })

  it('fails the workflow when the uploaded analysis does not pass the quality gate', () => {
    const workflow = readRepositorySource('.gitea/workflows/sonarqube.yml')

    expect(workflow).toContain('Verify SonarQube quality gate')
    expect(workflow).toContain("report_path='.scannerwork/report-task.txt'")
    expect(workflow).toContain('index($0, "ceTaskUrl=") == 1')
    expect(workflow).not.toContain("awk -F= '$1 == \"ceTaskUrl\" { print $2 }'")
    expect(workflow).toContain('json_value()')
    expect(workflow).toContain("node -e '")
    expect(workflow).not.toContain('jq -r')
    expect(workflow).toContain('api/qualitygates/project_status?analysisId=$analysis_id')
    expect(workflow).toContain("if [ \"$quality_gate_status\" = 'OK' ]; then")
    expect(workflow).toContain("Timed out waiting for the SonarQube quality gate")
  })
})
