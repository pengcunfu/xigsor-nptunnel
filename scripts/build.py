#!/usr/bin/env python3
# -*- coding: utf-8 -*-

"""
打包脚本
使用PyInstaller将程序打包成可执行文件
"""

import os
import sys
import shutil
import subprocess

def install_dependencies():
    """安装打包所需的依赖"""
    print("正在安装打包依赖...")
    subprocess.run([sys.executable, "-m", "pip", "install", "pyinstaller"], check=True)

def build_executable():
    """构建可执行文件"""
    print("正在构建可执行文件...")

    # 获取项目根目录
    script_dir = os.path.dirname(os.path.abspath(__file__))
    project_root = os.path.dirname(script_dir)
    os.chdir(project_root)

    # 检查图标文件
    icon_path = "icon.png" if os.path.exists("icon.png") else ""

    # PyInstaller命令参数
    cmd = [
        "pyinstaller",
        "--name=内网穿透工具",
        "--windowed",  # 无控制台窗口
        "--onefile",   # 单文件模式
        "--add-data=app;app",  # 添加app目录
        "--add-data=README.md;.",  # 添加README文件
        "main.py"
    ]

    if icon_path:
        cmd.insert(-1, f"--icon={icon_path}")

    # 移除空的参数
    cmd = [arg for arg in cmd if arg]

    try:
        result = subprocess.run(cmd, check=True)
        print("构建成功!")
        return True
    except subprocess.CalledProcessError as e:
        print(f"构建失败: {e}")
        return False

def create_installer():
    """创建安装包 (可选)"""
    dist_dir = "dist"
    if os.path.exists(dist_dir):
        exe_files = [f for f in os.listdir(dist_dir) if f.endswith('.exe')]
        if exe_files:
            print(f"可执行文件已生成: {os.path.join(dist_dir, exe_files[0])}")
            print("您可以将此文件分发给其他用户使用")

def clean_build_files():
    """清理构建文件"""
    build_dirs = ["build", "dist", "__pycache__"]
    build_files = ["内网穿透工具.spec"]

    for item in build_dirs:
        if os.path.exists(item):
            try:
                shutil.rmtree(item)
                print(f"已清理: {item}")
            except Exception as e:
                print(f"清理失败 {item}: {e}")

    for item in build_files:
        if os.path.exists(item):
            try:
                os.remove(item)
                print(f"已清理: {item}")
            except Exception as e:
                print(f"清理失败 {item}: {e}")

def main():
    """主函数"""
    print("=== 内网穿透工具打包脚本 ===")

    # 询问是否清理之前的构建文件
    clean = input("是否清理之前的构建文件? (y/n): ").lower().strip() == 'y'
    if clean:
        clean_build_files()

    # 安装依赖
    try:
        install_dependencies()
    except Exception as e:
        print(f"安装依赖失败: {e}")
        print("请手动运行: pip install pyinstaller")
        return

    # 构建可执行文件
    if build_executable():
        create_installer()
        print("\n打包完成!")
        print("可执行文件位于 dist/ 目录中")
    else:
        print("打包失败!")

if __name__ == "__main__":
    main()