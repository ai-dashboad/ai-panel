#!/usr/bin/env node

/**
 * Playwright自动化注册脚本
 * 使用方法：
 * 1. 设置环境变量：
 *    export GMAIL_EMAIL="your-email@gmail.com"
 *    export GMAIL_PASSWORD="your-secure-password"
 * 2. 运行脚本：node scripts/playwright-auto-register.js
 */

const { chromium } = require('playwright');

// 检查环境变量
function getCredentials() {
    const email = process.env.GMAIL_EMAIL;
    const password = process.env.GMAIL_PASSWORD;

    if (!email || !password) {
        console.error('❌ 缺少环境变量！请先运行：');
        console.error('export GMAIL_EMAIL="your-email@gmail.com"');
        console.error('export GMAIL_PASSWORD="your-secure-password"');
        process.exit(1);
    }

    console.log('✅ 环境变量读取成功');
    console.log(`📧 将使用邮箱: ${email}`);

    return { email, password };
}

// DeepSeek自动化注册
async function autoRegisterDeepSeek(browser, email, password) {
    const page = await browser.newPage();

    try {
        console.log('\n🚀 开始自动注册DeepSeek...');

        await page.goto('https://platform.deepseek.com/sign_up');

        // 等待页面加载
        await page.waitForSelector('input[placeholder*="Email"], input[placeholder*="email"]', { timeout: 10000 });

        // 填写邮箱
        const emailInput = await page.locator('input[placeholder*="Email"], input[placeholder*="email"]').first();
        await emailInput.fill(email);
        console.log('✅ 邮箱填写完成');

        // 填写密码
        const passwordInputs = await page.locator('input[type="password"]');
        const count = await passwordInputs.count();

        if (count >= 2) {
            await passwordInputs.nth(0).fill(password);
            await passwordInputs.nth(1).fill(password); // 确认密码
            console.log('✅ 密码填写完成');
        }

        // 发送验证码
        const sendCodeButton = await page.locator('button:has-text("Send code"), button:has-text("发送验证码")').first();
        if (await sendCodeButton.isVisible()) {
            await sendCodeButton.click();
            console.log('📧 验证码已发送到邮箱');
        }

        // 等待用户手动输入验证码
        console.log('\n⏰ 请检查你的邮箱，找到DeepSeek验证码并手动输入');
        console.log('💡 验证码通常在几分钟内到达，也请检查垃圾邮件文件夹');

        // 等待用户完成验证码输入并注册成功
        await page.waitForURL('**/console/**', { timeout: 300000 }); // 等待5分钟
        console.log('🎉 DeepSeek注册成功！');

        return true;
    } catch (error) {
        console.error(`❌ DeepSeek注册失败: ${error.message}`);

        // 截图调试
        await page.screenshot({ path: 'deepseek-error.png' });
        console.log('📸 错误截图保存为: deepseek-error.png');

        return false;
    } finally {
        await page.close();
    }
}

// OpenRouter自动化注册
async function autoRegisterOpenRouter(browser, email, password) {
    const page = await browser.newPage();

    try {
        console.log('\n🚀 开始自动注册OpenRouter...');

        await page.goto('https://openrouter.ai/sign-up');

        // 等待页面加载
        await page.waitForSelector('input[placeholder*="email"]', { timeout: 10000 });

        // 填写邮箱
        await page.fill('input[placeholder*="email"]', email);
        console.log('✅ 邮箱填写完成');

        // 填写密码
        await page.fill('input[placeholder*="password"]', password);
        console.log('✅ 密码填写完成');

        // 同意条款
        await page.check('input[type="checkbox"]');
        console.log('✅ 已同意服务条款');

        // 点击注册
        await page.click('button:has-text("Continue")');
        console.log('🚀 注册请求已提交');

        // 等待跳转到dashboard或验证页面
        await page.waitForURL('**/dashboard/**', { timeout: 60000 });
        console.log('🎉 OpenRouter注册成功！');

        return true;
    } catch (error) {
        console.error(`❌ OpenRouter注册失败: ${error.message}`);

        // 截图调试
        await page.screenshot({ path: 'openrouter-error.png' });
        console.log('📸 错误截图保存为: openrouter-error.png');

        return false;
    } finally {
        await page.close();
    }
}

// 主函数
async function main() {
    const { email, password } = getCredentials();

    const browser = await chromium.launch({ headless: false }); // 设置为false以便调试

    try {
        console.log('\n🤖 开始自动化注册AI服务...');

        // 注册DeepSeek
        const deepseekSuccess = await autoRegisterDeepSeek(browser, email, password);

        if (deepseekSuccess) {
            console.log('\n✅ DeepSeek注册完成，继续注册OpenRouter...');
            await autoRegisterOpenRouter(browser, email, password);
        }

        console.log('\n🎯 注册流程完成！请检查邮箱验证链接');

    } catch (error) {
        console.error('❌ 自动化注册出错:', error);
    } finally {
        await browser.close();
    }
}

// 运行主函数
if (require.main === module) {
    main().catch(console.error);
}