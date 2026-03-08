"""
日志查看器对话框
"""

from PySide6.QtWidgets import (QDialog, QVBoxLayout, QHBoxLayout,
                             QLabel, QTextEdit, QPushButton,
                             QFileDialog, QMessageBox)
from PySide6.QtCore import Qt
from PySide6.QtGui import QFont


class LogViewerDialog(QDialog):
    """日志查看器对话框"""

    def __init__(self, parent=None):
        super().__init__(parent)
        self.setWindowTitle("操作日志")
        self.setMinimumSize(700, 500)
        self.resize(800, 600)

        self.init_ui()

    def init_ui(self):
        """初始化UI"""
        layout = QVBoxLayout(self)

        # 日志文本框
        self.log_text = QTextEdit()
        self.log_text.setReadOnly(True)
        self.log_text.setFont(QFont("Consolas", 9))
        layout.addWidget(self.log_text)

        # 日志控制按钮
        log_control_layout = QHBoxLayout()

        self.clear_log_btn = QPushButton("清空日志")
        self.clear_log_btn.clicked.connect(self.clear_log)
        log_control_layout.addWidget(self.clear_log_btn)

        self.save_log_btn = QPushButton("保存日志")
        self.save_log_btn.clicked.connect(self.save_log)
        log_control_layout.addWidget(self.save_log_btn)

        log_control_layout.addStretch()

        self.close_btn = QPushButton("关闭")
        self.close_btn.clicked.connect(self.accept)
        log_control_layout.addWidget(self.close_btn)

        layout.addLayout(log_control_layout)

    def append_log(self, message):
        """添加日志消息"""
        self.log_text.append(message)

    def set_log_content(self, content):
        """设置日志内容"""
        self.log_text.setHtml(content)

    def get_log_content(self):
        """获取日志内容"""
        return self.log_text.toPlainText()

    def clear_log(self):
        """清空日志"""
        self.log_text.clear()

    def save_log(self):
        """保存日志"""
        file_path, _ = QFileDialog.getSaveFileName(
            self, "保存日志", "frp_log.txt", "文本文件 (*.txt);;所有文件 (*)"
        )
        if file_path:
            try:
                with open(file_path, 'w', encoding='utf-8') as f:
                    f.write(self.log_text.toPlainText())
                QMessageBox.information(self, "成功", f"日志已保存到: {file_path}")
            except Exception as e:
                QMessageBox.critical(self, "错误", f"保存日志失败: {str(e)}")
