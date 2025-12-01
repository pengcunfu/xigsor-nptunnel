#!/usr/bin/env python3
# -*- coding: utf-8 -*-

"""
运行脚本
简化程序启动过程
"""

import sys
import os

# 检查Python版本
if sys.version_info < (3, 8):
    print("错误: 需要Python 3.8或更高版本")
    print(f"当前版本: {sys.version}")
    sys.exit(1)

# 检查依赖
try:
    import PySide6
    import paramiko
    import requests
except ImportError as e:
    print(f"错误: 缺少依赖包 {e}")
    print("请运行: pip install -r requirements.txt")
    sys.exit(1)

# 添加app目录到Python路径
script_dir = os.path.dirname(os.path.abspath(__file__))
project_root = os.path.dirname(script_dir)
app_dir = os.path.join(project_root, 'app')
sys.path.insert(0, app_dir)

# 启动主程序
try:
    from main_window import MainWindow
    from PySide6.QtWidgets import QApplication

    app = QApplication(sys.argv)
    window = MainWindow()
    window.show()
    sys.exit(app.exec())

except Exception as e:
    print(f"启动程序失败: {e}")
    sys.exit(1)